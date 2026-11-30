package sesemail

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/aws/retry"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/sesv2"

	"github.com/AmyDe/town-crier/api-go/internal/email"
)

// newRetryingClient builds a Client with the production SES options, shortening
// only the retry backoff.
func newRetryingClient(url string, creds aws.CredentialsProvider, httpClient *http.Client) *Client {
	opts := sendOptions("eu-west-2", creds, httpClient)
	opts.BaseEndpoint = aws.String(url)
	opts.Retryer = retry.AddWithMaxBackoffDelay(opts.Retryer, time.Millisecond)
	return newClient(sesv2.New(opts), "town-crier-transactional")
}

func staticCreds() aws.CredentialsProvider {
	return credentials.NewStaticCredentialsProvider("AKID", "secret", "")
}

// countingServer reads each request in full before handing it to respond.
func countingServer(t *testing.T, respond http.HandlerFunc) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		hits.Add(1)
		respond(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func awsError(status int, code string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Amzn-Errortype", code)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"message":"nope"}`))
	}
}

func dropConnection(w http.ResponseWriter, _ *http.Request) {
	conn, _, err := http.NewResponseController(w).Hijack()
	if err == nil {
		_ = conn.Close()
	}
}

func assertStatusUnknown(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, email.ErrAcceptedStatusUnknown) {
		t.Errorf("err = %v, want email.ErrAcceptedStatusUnknown", err)
	}
	if errors.Is(err, ErrSendFailed) {
		t.Errorf("err = %v, must not be ErrSendFailed", err)
	}
}

func assertSendFailed(t *testing.T, err error) {
	t.Helper()
	if !errors.Is(err, ErrSendFailed) {
		t.Errorf("err = %v, want ErrSendFailed", err)
	}
	if errors.Is(err, email.ErrAcceptedStatusUnknown) {
		t.Errorf("err = %v, must not be email.ErrAcceptedStatusUnknown", err)
	}
}

func TestClient_SendAmbiguousOutcomeIsStatusUnknownAndNotRetried(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		respond http.HandlerFunc
	}{
		{name: "500", respond: awsError(http.StatusInternalServerError, "InternalFailure")},
		{name: "503", respond: awsError(http.StatusServiceUnavailable, "ServiceUnavailable")},
		{name: "connection dropped after request", respond: dropConnection},
		{name: "unreadable success response", respond: func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write([]byte(`{"MessageId":`))
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv, hits := countingServer(t, tt.respond)

			err := newRetryingClient(srv.URL, staticCreds(), srv.Client()).Send(context.Background(), testMessage())

			assertStatusUnknown(t, err)
			if got := hits.Load(); got != 1 {
				t.Errorf("SendEmail attempts = %d, want 1", got)
			}
		})
	}
}

func TestClient_SendTimeoutAfterRequestIsStatusUnknown(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		clientTimeout time.Duration
		ctxTimeout    time.Duration
	}{
		{name: "context deadline", clientTimeout: time.Minute, ctxTimeout: 500 * time.Millisecond},
		{name: "http client timeout", clientTimeout: 500 * time.Millisecond, ctxTimeout: time.Minute},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			release := make(chan struct{})
			srv, hits := countingServer(t, func(http.ResponseWriter, *http.Request) { <-release })
			t.Cleanup(func() { close(release) })
			httpClient := srv.Client()
			httpClient.Timeout = tt.clientTimeout
			ctx, cancel := context.WithTimeout(context.Background(), tt.ctxTimeout)
			defer cancel()

			err := newRetryingClient(srv.URL, staticCreds(), httpClient).Send(ctx, testMessage())

			assertStatusUnknown(t, err)
			if got := hits.Load(); got != 1 {
				t.Errorf("SendEmail attempts = %d, want 1", got)
			}
		})
	}
}

func TestClient_SendRetriesThrottlingThenReportsRateLimited(t *testing.T) {
	t.Parallel()

	srv, hits := countingServer(t, awsError(http.StatusTooManyRequests, "TooManyRequestsException"))

	err := newRetryingClient(srv.URL, staticCreds(), srv.Client()).Send(context.Background(), testMessage())

	assertSendFailed(t, err)
	if !errors.Is(err, email.ErrRateLimited) {
		t.Errorf("err = %v, want email.ErrRateLimited", err)
	}
	if got := hits.Load(); int(got) != retry.DefaultMaxAttempts {
		t.Errorf("SendEmail attempts = %d, want %d", got, retry.DefaultMaxAttempts)
	}
}

func TestClient_SendRejectionIsDefiniteFailureAndNotRetried(t *testing.T) {
	t.Parallel()

	for _, code := range []string{"MessageRejected", "BadRequestException"} {
		t.Run(code, func(t *testing.T) {
			t.Parallel()

			srv, hits := countingServer(t, awsError(http.StatusBadRequest, code))

			err := newRetryingClient(srv.URL, staticCreds(), srv.Client()).Send(context.Background(), testMessage())

			assertSendFailed(t, err)
			if got := hits.Load(); got != 1 {
				t.Errorf("SendEmail attempts = %d, want 1", got)
			}
		})
	}
}

// A failure before the request leaves must stay definite: reporting it as
// unknown would make the digest mark an unsent email as sent.
func TestClient_SendFailureBeforeRequestIsDefinite(t *testing.T) {
	t.Parallel()

	t.Run("connection refused", func(t *testing.T) {
		t.Parallel()

		srv := httptest.NewServer(http.NotFoundHandler())
		srv.Close()

		err := newRetryingClient(srv.URL, staticCreds(), &http.Client{}).Send(context.Background(), testMessage())

		assertSendFailed(t, err)
	})

	t.Run("credential exchange times out", func(t *testing.T) {
		t.Parallel()

		srv, hits := countingServer(t, func(http.ResponseWriter, *http.Request) {})
		creds := aws.CredentialsProviderFunc(func(context.Context) (aws.Credentials, error) {
			return aws.Credentials{}, context.DeadlineExceeded
		})

		err := newRetryingClient(srv.URL, creds, srv.Client()).Send(context.Background(), testMessage())

		assertSendFailed(t, err)
		if got := hits.Load(); got != 0 {
			t.Errorf("SendEmail attempts = %d, want 0", got)
		}
	})
}

func TestClient_SendDoesNotCarryAmbiguityPastThrottledAttempt(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	srv, _ := countingServer(t, awsError(http.StatusTooManyRequests, "TooManyRequestsException"))
	var calls atomic.Int32
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		if calls.Add(1) > 1 {
			return nil, errors.New("dial refused")
		}
		return srv.Client().Transport.RoundTrip(r)
	})

	err := newRetryingClient(srv.URL, staticCreds(), &http.Client{Transport: transport}).Send(ctx, testMessage())

	assertSendFailed(t, err)
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
