//go:build integration

package addresshides_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/authorities"
	"github.com/AmyDe/town-crier/api-go/internal/sharepage"
)

func TestShareRoutes_LeaveOutCoveredApplications(t *testing.T) {
	store, pool := newStore(t)
	ctx := context.Background()

	seed(t, pool, 301, "23/0001/EXACT", "9 Hidden Lane", nil, nil)
	seed(t, pool, 301, "23/0003/OPEN", "12 Example Road", nil, nil)
	if _, err := pool.Exec(ctx,
		"INSERT INTO address_hides (authority_code, address, address_key) VALUES ('301', $1, address_key($1))",
		"9 Hidden Lane"); err != nil {
		t.Fatalf("seed rule: %v", err)
	}

	mux := http.NewServeMux()
	appStore := applications.NewPostgresStore(pool)
	sharepage.Routes(mux, appStore, authorities.NewLookup(), store, nil, slog.New(slog.DiscardHandler))
	sharepage.ImageRoutes(mux, appStore, authorities.NewLookup(), store, sharepage.NewOSMTileClient(), nil, slog.New(slog.DiscardHandler))

	get := func(path string) (int, string) {
		t.Helper()
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil)
		req.Header.Set("User-Agent", "Mozilla/5.0 (X11; Linux x86_64) Chrome/120.0 Safari/537.36")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		body, _ := io.ReadAll(rec.Body)
		return rec.Code, string(body)
	}

	t.Run("share page of a covered application shows no address", func(t *testing.T) {
		code, body := get("/a/croydon/23/0001/EXACT")
		if code != http.StatusOK {
			t.Fatalf("status = %d, want 200", code)
		}
		if strings.Contains(body, "Hidden Lane") {
			t.Error("share page body holds the hidden address")
		}
	})

	t.Run("share page of an uncovered application shows its address", func(t *testing.T) {
		code, body := get("/a/croydon/23/0003/OPEN")
		if code != http.StatusOK || !strings.Contains(body, "12 Example Road") {
			t.Errorf("status = %d, address shown = %v, want 200 and true", code, strings.Contains(body, "12 Example Road"))
		}
	})

	t.Run("share image of a covered application is not found", func(t *testing.T) {
		if code, _ := get("/og/croydon/23/0001/EXACT"); code != http.StatusNotFound {
			t.Errorf("status = %d, want 404", code)
		}
	})
}
