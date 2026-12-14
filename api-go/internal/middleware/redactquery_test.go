package middleware

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestRedactQuery_ReplacesSpanQueryButHandlerSeesRealQuery(t *testing.T) {
	for _, tc := range []struct {
		name      string
		target    string
		wantAttr  bool
		wantQuery string
	}{
		{"with query", "/v1/admin/users?search=someone@example.com&lat=51.5", true, "search=someone@example.com&lat=51.5"},
		{"no query", "/v1/admin/users", false, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prev := otel.GetTracerProvider()
			rec := tracetest.NewSpanRecorder()
			tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
			otel.SetTracerProvider(tp)
			t.Cleanup(func() {
				_ = tp.Shutdown(context.Background())
				otel.SetTracerProvider(prev)
			})

			var seen string
			inner := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = r.URL.RawQuery })
			h := otelhttp.NewHandler(RedactQuery(inner), "test")

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, tc.target, nil))

			if seen != tc.wantQuery {
				t.Errorf("handler saw query %q, want %q", seen, tc.wantQuery)
			}
			spans := rec.Ended()
			if len(spans) != 1 {
				t.Fatalf("got %d spans, want 1", len(spans))
			}
			var got string
			var found bool
			for _, kv := range spans[0].Attributes() {
				if string(kv.Key) == "url.query" {
					got, found = kv.Value.AsString(), true
				}
			}
			if tc.wantAttr && got != "REDACTED" {
				t.Errorf("url.query = %q, want REDACTED", got)
			}
			if !tc.wantAttr && found {
				t.Errorf("url.query = %q, want absent", got)
			}
		})
	}
}
