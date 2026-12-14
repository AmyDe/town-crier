package middleware

import (
	"net/http"

	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

// RedactQuery overwrites the request span's url.query attribute with a fixed
// placeholder whenever the request carries a query string, so user-supplied
// values (emails, coordinates) never reach the exporter. The request itself is
// untouched and handlers still read the real query.
//
// It must run inside otelhttp.NewHandler so the span is in the request context.
// otelhttp records the raw query when it starts the span; the OTel SDK keeps the
// LAST value written for a duplicate key, so setting it again overwrites it.
func RedactQuery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			if span := trace.SpanFromContext(r.Context()); span.IsRecording() {
				span.SetAttributes(semconv.URLQuery("REDACTED"))
			}
		}
		next.ServeHTTP(w, r)
	})
}
