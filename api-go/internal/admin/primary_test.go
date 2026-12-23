package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
)

type fakeLedgerWriter struct {
	grants  []entitlements.Grant
	after   entitlements.Cache
	err     error
	changes []entitlements.Change
}

func (f *fakeLedgerWriter) Write(_ context.Context, _ string, build entitlements.Builder) (entitlements.WriteResult, error) {
	if f.err != nil {
		return entitlements.WriteResult{}, f.err
	}
	changes, err := build(entitlements.Cache{}, f.grants)
	f.changes = changes
	return entitlements.WriteResult{After: f.after}, err
}

func grantPrimary(t *testing.T, ledger *fakeLedgerWriter, store *fakeAdminStore, auth0 *fakeTierSync, tier string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Routes(mux, "k", store, nil, nil, nil, nil, auth0, nil, &fakeOfferStore{}, &fakeGenerator{},
		func() time.Time { return ledgerNow }, slog.New(slog.DiscardHandler), WithLedger(ledger))
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPut, "/v1/admin/subscriptions",
		strings.NewReader(`{"email":"u@example.com","tier":"`+tier+`"}`))
	req.Header.Set("X-Admin-Key", "k")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func TestPrimaryGrant_ReturnsTheStoredTier(t *testing.T) {
	t.Parallel()
	ledger := &fakeLedgerWriter{grants: ledgerGrants(), after: entitlements.Cache{Tier: entitlements.TierPro}}
	store, auth0 := ledgerStore(t), &fakeTierSync{}

	rec := grantPrimary(t, ledger, store, auth0, "Free")

	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"tier":"Pro"`) {
		t.Errorf("status = %d %s", rec.Code, rec.Body)
	}
	if store.saved != nil {
		t.Error("primary mode saved the profile directly")
	}
	for _, c := range ledger.changes {
		if c.Source != entitlements.SourceAdmin && c.Source != entitlements.SourceOfferCode {
			t.Errorf("changed a %s grant", c.Source)
		}
	}
}

func TestPrimaryGrant_Failures(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		err    error
		status int
	}{
		"ledger down": {errors.New("down"), http.StatusInternalServerError},
		"erased":      {entitlements.ErrUserNotFound, http.StatusNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			rec := grantPrimary(t, &fakeLedgerWriter{err: tc.err}, ledgerStore(t), &fakeTierSync{}, "Pro")
			if rec.Code != tc.status {
				t.Errorf("status = %d, want %d", rec.Code, tc.status)
			}
		})
	}
}
