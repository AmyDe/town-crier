//go:build integration

package addresshides_test

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/authorities"
)

func TestBySlugRead_LeavesOutCoveredApplications(t *testing.T) {
	store, pool := newStore(t)
	ctx := context.Background()

	seedAt := func(name, address, postcode string) {
		t.Helper()
		seed(t, pool, 301, name, address, nil, nil)
		if postcode == "" {
			return
		}
		if _, err := pool.Exec(ctx, "UPDATE applications SET postcode = $1 WHERE planit_name = $2", postcode, name); err != nil {
			t.Fatalf("set postcode: %v", err)
		}
	}
	seedAt("23/0001/EXACT", "9 Hidden Lane", "")
	seedAt("23/0002/POSTCODE", "22A Example Road", "AB1 2CD")
	seedAt("23/0003/OPEN", "12 Example Road", "AB1 2CD")

	if _, err := pool.Exec(ctx,
		"INSERT INTO address_hides (authority_code, address, address_key) VALUES ('301', $1, address_key($1))",
		"9 Hidden Lane"); err != nil {
		t.Fatalf("seed exact rule: %v", err)
	}
	if _, err := pool.Exec(ctx,
		"INSERT INTO address_hides (postcode_key, number_key) VALUES ('ab1 2cd', '22a')"); err != nil {
		t.Fatalf("seed postcode rule: %v", err)
	}

	mux := http.NewServeMux()
	applications.Routes(mux, applications.NewPostgresStore(pool), nil, authorities.NewLookup(), store, slog.New(slog.DiscardHandler))

	get := func(path string) int {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
		return rec.Code
	}
	for _, tc := range []struct {
		name string
		path string
		want int
	}{
		{"exact rule", "/v1/applications/by-slug/croydon/23/0001/EXACT", http.StatusNotFound},
		{"postcode rule", "/v1/applications/by-slug/croydon/23/0002/POSTCODE", http.StatusNotFound},
		{"uncovered neighbour", "/v1/applications/by-slug/croydon/23/0003/OPEN", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := get(tc.path); got != tc.want {
				t.Errorf("status = %d, want %d", got, tc.want)
			}
		})
	}
}
