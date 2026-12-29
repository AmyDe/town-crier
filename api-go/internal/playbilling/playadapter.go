package playbilling

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/platform/googleauth"
)

const (
	defaultBaseURL   = "https://androidpublisher.googleapis.com"
	publisherScope   = "https://www.googleapis.com/auth/androidpublisher"
	playTimeout      = 10 * time.Second
	maxResponseBytes = 1 << 20
)

// NewHTTPClient returns the timed, otel-instrumented client for Play calls.
func NewHTTPClient() *http.Client {
	return newHTTPClient(http.DefaultTransport)
}

func newHTTPClient(base http.RoundTripper, opts ...otelhttp.Option) *http.Client {
	client := &http.Client{
		Timeout:       playTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	// Innermost, so it overwrites the span's url.full (which holds the purchase
	// token) after otelhttp starts the span.
	client.Transport = &platform.RedactingTransport{Next: base, Redact: redactPlayURL}
	return platform.WrapHTTPClient(client, func(string, *http.Request) string {
		return "Google Play API"
	}, opts...)
}

// NewPacedHTTPClient is NewHTTPClient starting at most one request per
// interval.
func NewPacedHTTPClient(interval time.Duration) *http.Client {
	return newPacedHTTPClient(interval)
}

func newPacedHTTPClient(interval time.Duration, opts ...otelhttp.Option) *http.Client {
	return newHTTPClient(platform.NewPacedTransport(http.DefaultTransport, interval), opts...)
}

// redactPlayURL keeps the path as far as the package name.
func redactPlayURL(r *http.Request) string {
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 5)
	return r.URL.Scheme + "://" + r.URL.Host + "/" + strings.Join(parts[:min(len(parts), 4)], "/")
}

type tokenSource interface {
	Token(ctx context.Context) (string, error)
}

// Client is the Play Developer API for one app package.
type Client struct {
	http      *http.Client
	tokens    tokenSource
	purchases string
}

// NewClient returns a Client for packageName authenticated by the service
// account JSON. httpClient should come from NewHTTPClient. A non-empty baseURL
// replaces the API host.
func NewClient(packageName string, serviceAccountJSON []byte, httpClient *http.Client, baseURL string, now func() time.Time) (*Client, error) {
	tokens, err := googleauth.NewProvider(serviceAccountJSON, publisherScope, httpClient, now)
	if err != nil {
		return nil, fmt.Errorf("play client: %w", googleauth.ErrInvalidServiceAccount)
	}
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return &Client{
		http:      httpClient,
		tokens:    tokens,
		purchases: baseURL + "/androidpublisher/v3/applications/" + url.PathEscape(packageName) + "/purchases/",
	}, nil
}

type accountIdentifiers struct {
	ObfuscatedExternalAccountID string `json:"obfuscatedExternalAccountId"`
}

const ackPending = "ACKNOWLEDGEMENT_STATE_PENDING"

// Subscription fetches a subscription purchase.
func (c *Client) Subscription(ctx context.Context, token string) (Subscription, error) {
	var res struct {
		SubscriptionState    string              `json:"subscriptionState"`
		AcknowledgementState string              `json:"acknowledgementState"`
		TestPurchase         *struct{}           `json:"testPurchase"`
		LinkedPurchaseToken  string              `json:"linkedPurchaseToken"`
		StartTime            time.Time           `json:"startTime"`
		Identifiers          *accountIdentifiers `json:"externalAccountIdentifiers"`
		OutOfApp             *struct {
			ExpiredPurchaseToken string              `json:"expiredPurchaseToken"`
			Identifiers          *accountIdentifiers `json:"expiredExternalAccountIdentifiers"`
		} `json:"outOfAppPurchaseContext"`
		LineItems []struct {
			ProductID    string    `json:"productId"`
			ExpiryTime   time.Time `json:"expiryTime"`
			OfferDetails struct {
				BasePlanID string `json:"basePlanId"`
			} `json:"offerDetails"`
			AutoRenewingPlan struct {
				AutoRenewEnabled bool `json:"autoRenewEnabled"`
			} `json:"autoRenewingPlan"`
			DeferredItemReplacement *struct{} `json:"deferredItemReplacement"`
			OfferPhase              struct {
				FreeTrial *struct{} `json:"freeTrial"`
			} `json:"offerPhase"`
		} `json:"lineItems"`
	}
	if err := c.do(ctx, "fetch subscription", http.MethodGet, "subscriptionsv2/tokens/"+url.PathEscape(token), nil, &res); err != nil {
		return Subscription{}, err
	}
	out := Subscription{
		State:       res.SubscriptionState,
		AckPending:  res.AcknowledgementState == ackPending,
		Test:        res.TestPurchase != nil,
		LinkedToken: res.LinkedPurchaseToken,
		StartTime:   res.StartTime,
	}
	if res.Identifiers != nil {
		out.AccountID = res.Identifiers.ObfuscatedExternalAccountID
	}
	if o := res.OutOfApp; o != nil {
		out.ExpiredToken = o.ExpiredPurchaseToken
		if o.Identifiers != nil {
			out.ExpiredAccountID = o.Identifiers.ObfuscatedExternalAccountID
		}
	}
	for _, i := range res.LineItems {
		out.Items = append(out.Items, LineItem{
			ProductID:           i.ProductID,
			BasePlanID:          i.OfferDetails.BasePlanID,
			ExpiryTime:          i.ExpiryTime,
			AutoRenew:           i.AutoRenewingPlan.AutoRenewEnabled,
			DeferredReplacement: i.DeferredItemReplacement != nil,
			FreeTrial:           i.OfferPhase.FreeTrial != nil,
		})
	}
	return out, nil
}

// Product fetches a one-time product purchase.
func (c *Client) Product(ctx context.Context, token string) (ProductPurchase, error) {
	var res struct {
		PurchaseStateContext struct {
			PurchaseState string `json:"purchaseState"`
		} `json:"purchaseStateContext"`
		AcknowledgementState        string    `json:"acknowledgementState"`
		TestPurchaseContext         *struct{} `json:"testPurchaseContext"`
		ObfuscatedExternalAccountID string    `json:"obfuscatedExternalAccountId"`
		PurchaseCompletionTime      time.Time `json:"purchaseCompletionTime"`
		ProductLineItem             []struct {
			ProductID string `json:"productId"`
		} `json:"productLineItem"`
	}
	if err := c.do(ctx, "fetch product", http.MethodGet, "productsv2/tokens/"+url.PathEscape(token), nil, &res); err != nil {
		return ProductPurchase{}, err
	}
	out := ProductPurchase{
		State:       res.PurchaseStateContext.PurchaseState,
		AckPending:  res.AcknowledgementState == ackPending,
		Test:        res.TestPurchaseContext != nil,
		AccountID:   res.ObfuscatedExternalAccountID,
		CompletedAt: res.PurchaseCompletionTime,
	}
	for _, i := range res.ProductLineItem {
		out.ProductIDs = append(out.ProductIDs, i.ProductID)
	}
	return out, nil
}

// AcknowledgeSubscription confirms delivery of a subscription purchase.
func (c *Client) AcknowledgeSubscription(ctx context.Context, productID, token string) error {
	path := "subscriptions/" + url.PathEscape(productID) + "/tokens/" + url.PathEscape(token) + ":acknowledge"
	return c.do(ctx, "acknowledge subscription", http.MethodPost, path, struct{}{}, nil)
}

// AcknowledgeProduct confirms delivery of a one-time product purchase.
func (c *Client) AcknowledgeProduct(ctx context.Context, productID, token string) error {
	path := "products/" + url.PathEscape(productID) + "/tokens/" + url.PathEscape(token) + ":acknowledge"
	return c.do(ctx, "acknowledge product", http.MethodPost, path, struct{}{}, nil)
}

// CancelSubscription cancels a subscription. It refunds nothing.
func (c *Client) CancelSubscription(ctx context.Context, token string, how CancellationType) error {
	type cancellation struct {
		CancellationType CancellationType `json:"cancellationType"`
	}
	body := struct {
		CancellationContext cancellation `json:"cancellationContext"`
	}{cancellation{how}}
	return c.do(ctx, "cancel subscription", http.MethodPost, "subscriptionsv2/tokens/"+url.PathEscape(token)+":cancel", body, nil)
}

// VoidedPurchases returns one page of the purchases Google took back in the
// last 30 days, subscriptions included. pageToken is empty for the first page.
func (c *Client) VoidedPurchases(ctx context.Context, pageToken string) (VoidedPage, error) {
	var res struct {
		VoidedPurchases []struct {
			PurchaseToken string `json:"purchaseToken"`
			VoidedReason  int    `json:"voidedReason"`
		} `json:"voidedPurchases"`
		TokenPagination struct {
			NextPageToken string `json:"nextPageToken"`
		} `json:"tokenPagination"`
	}
	// startTime is left out: its default is the oldest Google accepts, and a
	// computed one is already too old when it arrives. type=1 adds
	// subscriptions.
	query := url.Values{"type": {"1"}}
	if pageToken != "" {
		query.Set("token", pageToken)
	}
	if err := c.do(ctx, "list voided purchases", http.MethodGet, "voidedpurchases?"+query.Encode(), nil, &res); err != nil {
		return VoidedPage{}, err
	}
	out := VoidedPage{NextPageToken: res.TokenPagination.NextPageToken}
	for _, v := range res.VoidedPurchases {
		out.Purchases = append(out.Purchases, VoidedPurchase{Token: v.PurchaseToken, Reason: v.VoidedReason})
	}
	return out, nil
}

func (c *Client) do(ctx context.Context, op, method, path string, in, out any) error {
	accessToken, err := c.tokens.Token(ctx)
	if err != nil {
		// The cause names only the token endpoint and Google's OAuth reply, and
		// without it a revoked key cannot be diagnosed.
		return fmt.Errorf("play %s: get access token: %w: %w", op, unavailable(err), err)
	}
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return fmt.Errorf("play %s: encode request: %w", op, err)
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.purchases+path, body) //nolint:gosec // G704: the host is configured; tokens and ids are path-escaped
	if err != nil {
		return fmt.Errorf("play %s: build request: %w", op, ErrRejected)
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := c.http.Do(req) //nolint:gosec // G704: see the request above
	if err != nil {
		return fmt.Errorf("play %s: %w", op, unavailable(err))
	}
	defer func() { _ = res.Body.Close() }()

	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("play %s: read reply: %w", op, unavailable(err))
	}
	if err := statusError(res.StatusCode); err != nil {
		return fmt.Errorf("play %s: status %d: %w", op, res.StatusCode, err)
	}
	if len(raw) > maxResponseBytes {
		return fmt.Errorf("play %s: reply too large: %w", op, ErrUnavailable)
	}
	if out == nil {
		return nil
	}
	// The decode error is dropped: it can quote the reply.
	if json.Unmarshal(raw, out) != nil {
		return fmt.Errorf("play %s: unreadable reply: %w", op, ErrUnavailable)
	}
	return nil
}

func statusError(status int) error {
	switch {
	case status >= 200 && status < 300:
		return nil
	case status == http.StatusNotFound || status == http.StatusGone:
		return ErrMissing
	case status == http.StatusUnauthorized || status == http.StatusForbidden || status == http.StatusTooManyRequests:
		return ErrUnavailable
	case status >= 400 && status < 500:
		return ErrRejected
	default:
		return ErrUnavailable
	}
}

// unavailable replaces err, because a transport error names the URL and so the
// purchase token. Only the context's own errors are kept.
func unavailable(err error) error {
	var ue *url.Error
	switch {
	case errors.Is(err, context.Canceled):
		return fmt.Errorf("%w: %w", ErrUnavailable, context.Canceled)
	case errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ue) && ue.Timeout()):
		return fmt.Errorf("%w: %w", ErrUnavailable, context.DeadlineExceeded)
	default:
		return fmt.Errorf("%w: request failed", ErrUnavailable)
	}
}
