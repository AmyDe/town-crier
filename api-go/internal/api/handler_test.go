package api

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/auth"
)

func TestMe_ReturnsSubjectAsUserId(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	Routes(mux, slog.New(slog.DiscardHandler))

	// The auth middleware would normally inject the subject; here we inject it
	// directly so the handler is tested in isolation.
	ctx := auth.WithSubject(t.Context(), "auth0|abc123")
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/me", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json; charset=utf-8" {
		t.Errorf("content-type = %q, want %q", got, "application/json; charset=utf-8")
	}
	if got := rec.Body.String(); got != `{"userId":"auth0|abc123"}` {
		t.Errorf("body = %q, want %q", got, `{"userId":"auth0|abc123"}`)
	}
}

func TestMe_EchoesInjectedSubject(t *testing.T) {
	t.Parallel()

	mux := http.NewServeMux()
	Routes(mux, slog.New(slog.DiscardHandler))

	ctx := auth.WithSubject(t.Context(), "google-oauth2|999")
	req := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/me", nil)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if got := rec.Body.String(); got != `{"userId":"google-oauth2|999"}` {
		t.Errorf("body = %q, want subject echoed", got)
	}
}
