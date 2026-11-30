package sesemail

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/AmyDe/town-crier/api-go/internal/email"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
)

const leakedAddress = "user@example.com"

func leakyBody(status int, code, body string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if code != "" {
			w.Header().Set("X-Amzn-Errortype", code)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}
}

// assertNoText walks the whole error tree, so that no wrapped error can leak
// through errors.As either.
func assertNoText(t *testing.T, err error, banned string) {
	t.Helper()
	if err == nil {
		return
	}
	if strings.Contains(err.Error(), banned) {
		t.Errorf("%T leaks %q: %v", err, banned, err)
	}
	switch wrapped := err.(type) { //nolint:errorlint // the walk visits every node itself
	case interface{ Unwrap() error }:
		assertNoText(t, wrapped.Unwrap(), banned)
	case interface{ Unwrap() []error }:
		for _, child := range wrapped.Unwrap() {
			assertNoText(t, child, banned)
		}
	}
}

func TestClient_SendErrorOmitsServerText(t *testing.T) {
	t.Parallel()

	message := `{"message":"Email address is not verified. The following identities failed the check: ` + leakedAddress + `"}`
	tests := []struct {
		name     string
		status   int
		code     string
		body     string
		want     []error
		wantText string
	}{
		{
			name: "rejection", status: http.StatusBadRequest, code: "MessageRejected", body: message,
			want: []error{ErrSendFailed}, wantText: "ses: MessageRejected (400)",
		},
		{
			name: "unmodelled code", status: http.StatusForbidden, code: "AccessDeniedException", body: message,
			want: []error{ErrSendFailed}, wantText: "ses: AccessDeniedException (403)",
		},
		{
			name: "throttled", status: http.StatusTooManyRequests, code: "TooManyRequestsException", body: message,
			want: []error{ErrSendFailed, email.ErrRateLimited}, wantText: "ses: TooManyRequestsException (429)",
		},
		{
			name: "server error", status: http.StatusInternalServerError, code: "InternalFailure", body: message,
			want: []error{email.ErrAcceptedStatusUnknown}, wantText: "ses: InternalFailure (500)",
		},
		{
			name: "unreadable success response", status: http.StatusOK, body: `{"MessageId": ` + leakedAddress,
			want: []error{email.ErrAcceptedStatusUnknown}, wantText: "ses: unreadable response (200)",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			srv, _ := countingServer(t, leakyBody(tt.status, tt.code, tt.body))

			err := newRetryingClient(srv.URL, staticCreds(), srv.Client()).Send(context.Background(), testMessage())

			for _, want := range tt.want {
				if !errors.Is(err, want) {
					t.Errorf("err = %v, want it to match %v", err, want)
				}
			}
			assertNoText(t, err, leakedAddress)
			if !strings.Contains(fmt.Sprint(err), tt.wantText) {
				t.Errorf("err = %v, want it to contain %q", err, tt.wantText)
			}
		})
	}
}

func TestClient_SendTransportErrorOmitsURLAndAddresses(t *testing.T) {
	t.Parallel()

	srv, _ := countingServer(t, dropConnection)
	parsed, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatalf("parse server URL: %v", err)
	}

	sendErr := newRetryingClient(srv.URL, staticCreds(), srv.Client()).Send(context.Background(), testMessage())

	if sendErr == nil {
		t.Fatal("Send succeeded, want a transport error")
	}
	for _, banned := range []string{parsed.Host, parsed.Hostname(), "outbound-emails", leakedAddress} {
		if strings.Contains(sendErr.Error(), banned) {
			t.Errorf("err = %v, must not contain %q", sendErr, banned)
		}
	}
}

func TestClient_SendSpanOmitsBodiesAndServerText(t *testing.T) {
	t.Parallel()

	srv, _ := countingServer(t, leakyBody(http.StatusBadRequest, "MessageRejected", `{"message":"`+leakedAddress+`"}`))
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	t.Cleanup(func() { _ = provider.Shutdown(context.Background()) })
	httpClient := platform.WrapHTTPClient(srv.Client(),
		func(string, *http.Request) string { return "SES email send" },
		otelhttp.WithTracerProvider(provider))

	_ = newRetryingClient(srv.URL, staticCreds(), httpClient).Send(context.Background(), testMessage())

	spans := recorder.Ended()
	if len(spans) != 1 {
		t.Fatalf("spans = %d, want 1", len(spans))
	}
	span := spans[0]
	recorded := span.Status().Description + fmt.Sprint(span.Attributes())
	for _, event := range span.Events() {
		recorded += event.Name + fmt.Sprint(event.Attributes)
	}
	for _, banned := range []string{leakedAddress, "Planning update", "<p>hi</p>"} {
		if strings.Contains(recorded, banned) {
			t.Errorf("span records %q: %s", banned, recorded)
		}
	}
}
