package admin

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

type spyLedger struct {
	grants  []entitlements.Grant
	err     error
	userIDs []string
	changes []entitlements.Change
}

func (s *spyLedger) Apply(context.Context, string, ...entitlements.Change) (entitlements.Result, error) {
	return entitlements.Result{}, s.err
}

func (s *spyLedger) ApplyFunc(_ context.Context, userID string, build entitlements.Builder) (entitlements.Result, error) {
	s.userIDs = append(s.userIDs, userID)
	changes, err := build(entitlements.Cache{}, s.grants)
	if err != nil {
		return entitlements.Result{}, err
	}
	s.changes = append(s.changes, changes...)
	return entitlements.Result{}, s.err
}

func (s *spyLedger) Record(context.Context, entitlements.Event) (entitlements.Outcome, error) {
	return "", s.err
}

func (s *spyLedger) Owner(context.Context, string, ...entitlements.Source) (string, error) {
	return "", s.err
}

var ledgerNow = time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)

func ledgerGrants() []entitlements.Grant {
	grant := func(source entitlements.Source, id string, status entitlements.Status) entitlements.Grant {
		return entitlements.Grant{Source: source, ExternalID: id, Status: status, Tier: entitlements.TierPro, AutoRenew: true}
	}
	return []entitlements.Grant{
		grant(entitlements.SourceApple, "apple-1", entitlements.StatusActive),
		grant(entitlements.SourceStripe, "stripe-1", entitlements.StatusActive),
		grant(entitlements.SourceAdmin, "admin-active", entitlements.StatusActive),
		grant(entitlements.SourceAdmin, "admin-revoked", entitlements.StatusRevoked),
		grant(entitlements.SourceOfferCode, "code-grace", entitlements.StatusGrace),
	}
}

func grantWithLedger(t *testing.T, ledger *spyLedger, auth0 tierSync, store *fakeAdminStore, tier string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Routes(mux, "k", store, nil, nil, nil, nil, auth0, nil, &fakeOfferStore{}, &fakeGenerator{},
		func() time.Time { return ledgerNow }, slog.New(slog.DiscardHandler),
		WithShadow(entitlements.NewShadow(ledger, slog.New(slog.DiscardHandler))))
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPut, "/v1/admin/subscriptions",
		strings.NewReader(`{"email":"u@example.com","tier":"`+tier+`"}`))
	req.Header.Set("X-Admin-Key", "k")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func ledgerStore(t *testing.T) *fakeAdminStore {
	t.Helper()
	p, err := profiles.NewProfile("auth0|u1", "u@example.com", ledgerNow)
	if err != nil {
		t.Fatal(err)
	}
	return &fakeAdminStore{byEmail: map[string]*profiles.UserProfile{"u@example.com": p}}
}

func requireRevoked(t *testing.T, c entitlements.Change, grants []entitlements.Grant) {
	t.Helper()
	for _, g := range grants {
		if g.ExternalID != c.ExternalID {
			continue
		}
		got := c.Mutate(&g)
		if got.Status != entitlements.StatusRevoked || got.RevokeReason != entitlements.RevokeAdmin || got.AutoRenew {
			t.Errorf("grant = %+v", got)
		}
		return
	}
	t.Errorf("no grant %q", c.ExternalID)
}

func keys(changes []entitlements.Change) []string {
	out := make([]string, 0, len(changes))
	for _, c := range changes {
		out = append(out, string(c.Source)+"/"+c.ExternalID)
	}
	return out
}

func TestGrant_ShadowFreeRevokesOurGrants(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{grants: ledgerGrants()}

	grantWithLedger(t, ledger, &fakeTierSync{}, ledgerStore(t), "Free")

	if want := []string{"admin/admin-active", "offer_code/code-grace"}; !reflect.DeepEqual(keys(ledger.changes), want) {
		t.Fatalf("changes = %v, want %v", keys(ledger.changes), want)
	}
	for _, c := range ledger.changes {
		if !c.EventAt.Equal(ledgerNow) || c.Event.Source != entitlements.EventSourceAdmin || c.Event.EventType != "grant_free" {
			t.Errorf("change = %+v", c)
		}
		requireRevoked(t, c, ledger.grants)
	}
	if !reflect.DeepEqual(ledger.userIDs, []string{"auth0|u1"}) {
		t.Errorf("users = %v", ledger.userIDs)
	}
}

func TestGrant_ShadowFreeWithNothingToRevokeIsAuditOnly(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{}

	grantWithLedger(t, ledger, &fakeTierSync{}, ledgerStore(t), "Free")

	if len(ledger.changes) != 1 || ledger.changes[0].Mutate != nil || ledger.changes[0].ExternalID != "" {
		t.Errorf("changes = %+v", ledger.changes)
	}
}

func TestGrant_ShadowPaidSetsOneAdminGrant(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{grants: ledgerGrants()}

	grantWithLedger(t, ledger, &fakeTierSync{err: errors.New("down")}, ledgerStore(t), "Personal")

	if len(ledger.changes) != 3 {
		t.Fatalf("changes = %v", keys(ledger.changes))
	}
	added := ledger.changes[0]
	if added.Source != entitlements.SourceAdmin || len(added.ExternalID) != 36 || !added.EventAt.Equal(ledgerNow) || added.Event.EventType != "grant" {
		t.Errorf("new grant change = %+v", added)
	}
	want := &entitlements.Grant{Tier: entitlements.TierPersonal, Status: entitlements.StatusActive, PeriodEnd: &profiles.AdminGrantExpiry}
	if got := added.Mutate(nil); !reflect.DeepEqual(got, want) {
		t.Errorf("grant = %+v", got)
	}
	for _, c := range ledger.changes[1:] {
		requireRevoked(t, c, ledger.grants)
	}
}

func TestGrant_ShadowSkipsAFailedSave(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{}
	store := ledgerStore(t)
	store.saveErr = errors.New("down")

	grantWithLedger(t, ledger, &fakeTierSync{}, store, "Pro")

	if len(ledger.userIDs) != 0 {
		t.Errorf("ledger called: %v", ledger.userIDs)
	}
}

func TestGrant_LedgerFailureLeavesTheResponseUnchanged(t *testing.T) {
	t.Parallel()
	on, off := ledgerStore(t), ledgerStore(t)

	got := grantWithLedger(t, &spyLedger{err: errors.New("down")}, &fakeTierSync{}, on, "Pro")
	mux := http.NewServeMux()
	Routes(mux, "k", off, nil, nil, nil, nil, &fakeTierSync{}, nil, &fakeOfferStore{}, &fakeGenerator{}, time.Now, slog.New(slog.DiscardHandler))
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPut, "/v1/admin/subscriptions",
		strings.NewReader(`{"email":"u@example.com","tier":"Pro"}`))
	req.Header.Set("X-Admin-Key", "k")
	want := httptest.NewRecorder()
	mux.ServeHTTP(want, req)

	if got.Code != want.Code || got.Body.String() != want.Body.String() || !reflect.DeepEqual(on.saved, off.saved) {
		t.Errorf("got %d %s, want %d %s", got.Code, got.Body, want.Code, want.Body)
	}
}
