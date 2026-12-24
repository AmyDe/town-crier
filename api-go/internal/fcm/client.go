package fcm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/codes"

	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/platform/googleauth"
)

// tracerName labels the "FCM delivery" wrapper span, distinct from the
// per-request "FCM push" HTTP client spans.
const tracerName = "github.com/AmyDe/town-crier/api-go/internal/fcm"

const (
	// maxRespBytes bounds the FCM error body read. FCM error bodies are a few
	// hundred bytes; 64 KiB is a generous ceiling.
	maxRespBytes = 64 << 10
	// requestTimeout bounds a single FCM (or token) HTTP request.
	requestTimeout = 30 * time.Second
)

// fcmErrorResponse is the FCM v1 non-2xx body, a google.rpc.Status. Its details
// mix types: FcmError carries errorCode, BadRequest carries fieldViolations.
type fcmErrorResponse struct {
	Error struct {
		Status  string `json:"status"`
		Message string `json:"message"`
		Details []struct {
			ErrorCode       string `json:"errorCode"`
			FieldViolations []struct {
				Field string `json:"field"`
			} `json:"fieldViolations"`
		} `json:"details"`
	} `json:"error"`
}

// Client is a direct FCM HTTP v1 push sender. It posts one request per device
// token (v1 has no multicast), attaches a cached service-account OAuth bearer,
// injects each token into the message body, and reports tokens FCM has rejected
// as permanently invalid (see isDeadToken) so the caller can prune them.
type Client struct {
	http      *http.Client
	tokens    *googleauth.Provider
	projectID string
	baseURL   string
	logger    *slog.Logger
	metrics   pushMetricsRecorder
}

// pushMetricsRecorder is the consumer-side slice of the metrics registry the
// client records towncrier.push.delivery_failed on. *metrics.Registry
// satisfies it; nil (the default) leaves the counter dark.
type pushMetricsRecorder interface {
	PushDeliveryFailed(ctx context.Context, platform string)
}

// WithMetrics wires the recorder Send calls PushDeliveryFailed on for a
// genuine per-device delivery failure (never for a routine invalid-token
// rejection). Returns c for chaining; the default nil recorder leaves the
// counter dark.
func (c *Client) WithMetrics(rec pushMetricsRecorder) *Client {
	c.metrics = rec
	return c
}

// NewClient builds a production FCM client from validated options. The caller
// guarantees opts.Enabled is true; when disabled, wire a NoOpSender instead.
func NewClient(opts Options, logger *slog.Logger, now func() time.Time) (*Client, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}

	httpClient := &http.Client{Timeout: requestTimeout}
	// The static span name keeps cardinality low (no per-device token).
	httpClient = platform.WrapHTTPClient(httpClient, func(string, *http.Request) string { return "FCM push" })
	return newClientWithBaseURL(opts, productionBaseURL, httpClient, logger, now)
}

// newClientWithBaseURL is the constructor seam shared by NewClient and tests. It
// takes an explicit FCM base URL and HTTP client; the token endpoint URL comes
// from the service-account JSON, so a test can point both at httptest servers.
func newClientWithBaseURL(opts Options, baseURL string, httpClient *http.Client, logger *slog.Logger, now func() time.Time) (*Client, error) {
	tokens, err := googleauth.NewProvider([]byte(opts.ServiceAccountJSON), firebaseMessagingScope, httpClient, now)
	if err != nil {
		var saErr *googleauth.ServiceAccountError
		if errors.As(err, &saErr) {
			return nil, fmt.Errorf("fcm: %w: %w", ErrInvalidServiceAccount, saErr.Err)
		}
		return nil, fmt.Errorf("fcm: %w", err)
	}
	return &Client{
		http:      httpClient,
		tokens:    tokens,
		projectID: opts.ProjectID,
		baseURL:   baseURL,
		logger:    logger,
	}, nil
}

// Send posts payload to each device token and returns the subset of tokens FCM
// rejected as permanently invalid. A per-device transport or server error is
// logged and skipped (the token is left for the next cycle), never returned as
// an error — one bad device must not abort the rest. payload is the FCM v1
// "message" object WITHOUT the token; Send injects each token itself.
func (c *Client) Send(ctx context.Context, tokens []string, payload json.RawMessage) ([]string, error) {
	var invalid []string
	for _, token := range tokens {
		rejected, err := c.sendOneTraced(ctx, token, payload)
		if err != nil {
			c.logger.ErrorContext(ctx, "fcm send failed", "token", redactToken(token), "error", err)
			continue
		}
		if rejected {
			invalid = append(invalid, token)
		}
	}
	return invalid, nil
}

// sendOneTraced wraps sendOne in an "FCM delivery" span so a per-device failure
// shows as one errored dependency even when it happened before the send itself
// (e.g. the OAuth token exchange), and records towncrier.push.delivery_failed.
// An invalid-token rejection (rejected=true, err=nil) is expected churn the
// caller prunes, so it is deliberately left off the span status and counter.
func (c *Client) sendOneTraced(ctx context.Context, token string, payload json.RawMessage) (rejected bool, err error) {
	ctx, span := otel.Tracer(tracerName).Start(ctx, "FCM delivery")
	defer span.End()

	rejected, err = c.sendOne(ctx, token, payload)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
		if c.metrics != nil {
			c.metrics.PushDeliveryFailed(ctx, "fcm")
		}
	}
	return rejected, err
}

// sendOne posts payload to a single device token, returning rejected=true when
// FCM reports the token is permanently invalid, and an error for every other
// failure. There is no retry loop: the token is left for the next cycle.
func (c *Client) sendOne(ctx context.Context, token string, payload json.RawMessage) (rejected bool, err error) {
	bearer, err := c.tokens.Token(ctx)
	if err != nil {
		// googleauth leaves token errors unprefixed for the caller to name.
		return false, fmt.Errorf("fcm: obtain access token: fcm: %w", err)
	}

	body, err := withToken(payload, token)
	if err != nil {
		return false, err
	}

	reqCtx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()

	url := c.baseURL + "/v1/projects/" + c.projectID + "/messages:send"
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return false, fmt.Errorf("fcm: build request: %w", err)
	}
	req.Header.Set("authorization", "Bearer "+bearer)
	req.Header.Set("content-type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return false, fmt.Errorf("fcm: request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxRespBytes))
	if err != nil {
		return false, fmt.Errorf("fcm: read response: %w", err)
	}

	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return false, nil
	}

	var failure fcmErrorResponse
	if err := json.Unmarshal(respBody, &failure); err != nil {
		return false, fmt.Errorf("fcm: http %d with an unrecognised body", resp.StatusCode)
	}
	status, errorCodes := failure.Error.Status, failure.errorCodes()
	if isDeadToken(failure) {
		c.logger.InfoContext(ctx, "fcm token rejected", "token", redactToken(token), "status", status, "errorCode", errorCodes)
		return true, nil
	}
	// The body's message is left out: it can echo the device token.
	return false, fmt.Errorf("fcm: http %d, status %q, errorCode %q", resp.StatusCode, status, errorCodes)
}

func (r fcmErrorResponse) errorCodes() string {
	var codes []string
	for _, d := range r.Error.Details {
		if d.ErrorCode != "" {
			codes = append(codes, d.ErrorCode)
		}
	}
	return strings.Join(codes, ",")
}

// isDeadToken reports whether an FCM error proves the device token is dead:
// UNREGISTERED, or INVALID_ARGUMENT that names the token. Nothing else counts,
// because a wrong project ID (404) or a bad payload (INVALID_ARGUMENT) fails
// every token and would delete every Android registration.
func isDeadToken(r fcmErrorResponse) bool {
	namesToken := strings.Contains(r.Error.Message, "not a valid FCM registration token")
	for _, d := range r.Error.Details {
		if d.ErrorCode == "UNREGISTERED" {
			return true
		}
		for _, v := range d.FieldViolations {
			if v.Field == "message.token" {
				namesToken = true
			}
		}
	}
	return r.Error.Status == "INVALID_ARGUMENT" && namesToken
}

// withToken injects the per-recipient token into a token-less FCM message object
// and wraps it in the {"message":{...}} envelope the v1 send endpoint expects.
// The message fields are preserved verbatim; only the token key is added.
func withToken(message json.RawMessage, token string) ([]byte, error) {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(message, &fields); err != nil {
		return nil, fmt.Errorf("fcm: parse message payload: %w", err)
	}
	tokenJSON, err := json.Marshal(token)
	if err != nil {
		return nil, fmt.Errorf("fcm: marshal token: %w", err)
	}
	fields["token"] = tokenJSON

	envelope := struct {
		Message map[string]json.RawMessage `json:"message"`
	}{Message: fields}
	return json.Marshal(envelope)
}

// redactToken keeps only an 8-character prefix so device tokens — which identify
// a user's device — never land in logs in full.
func redactToken(token string) string {
	if len(token) <= 8 {
		return "***"
	}
	return token[:8] + "..."
}

var (
	_ PushSender = (*Client)(nil)
	_ PushSender = (*NoOpSender)(nil)
)
