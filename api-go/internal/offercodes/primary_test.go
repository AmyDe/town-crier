package offercodes

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

type fakeLedger struct {
	now    time.Time
	grants []entitlements.Grant
	cache  entitlements.Cache
	err    error
}

func (f *fakeLedger) Write(_ context.Context, _ string, build entitlements.Builder) (entitlements.WriteResult, error) {
	if f.err != nil {
		return entitlements.WriteResult{}, f.err
	}
	changes, err := build(f.cache, f.grants)
	if err != nil {
		return entitlements.WriteResult{}, err
	}
	res := entitlements.WriteResult{Before: f.cache}
	for _, c := range changes {
		if c.Mutate == nil {
			continue
		}
		if g := c.Mutate(nil); g != nil {
			g.Source, g.ExternalID = c.Source, c.ExternalID
			f.grants = append(f.grants, *g)
		}
	}
	f.cache = entitlements.Project(f.cache, f.grants, f.now)
	res.After, res.Grants = f.cache, f.grants
	return res, nil
}

func redeemPrimary(t *testing.T, ledger *fakeLedger, codes codeStore, store *fakeProfileStore, auth0 *fakeTierSync) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Routes(mux, codes, store, auth0, nil, func() time.Time { return ledger.now }, slog.New(slog.DiscardHandler), WithLedger(ledger))
	req := httptest.NewRequestWithContext(auth.WithSubject(context.Background(), "u1"), http.MethodPost,
		"/v1/offer-codes/redeem", strings.NewReader(`{"code":"ABCDEFGHJKMN"}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

var primaryNow = time.Date(2026, 6, 13, 12, 0, 0, 0, time.UTC)

func primaryCodes(redeemed bool) *fakeCodeStore {
	codes := newFakeCodeStore()
	codes.codes["ABCDEFGHJKMN"] = OfferCode{Code: "ABCDEFGHJKMN", Tier: profiles.TierPro, DurationDays: 30, MaxRedemptions: 1}
	if redeemed {
		if err := codes.RedeemWithCAS(context.Background(), "ABCDEFGHJKMN", "u1", primaryNow.AddDate(0, 0, -1)); err != nil {
			panic(err)
		}
	}
	return codes
}

func primaryStore(t *testing.T) *fakeProfileStore {
	t.Helper()
	p, err := profiles.NewProfile("u1", "", primaryNow)
	if err != nil {
		t.Fatal(err)
	}
	return &fakeProfileStore{profile: p}
}

func offerGrant(status entitlements.Status) entitlements.Grant {
	end := primaryNow.AddDate(0, 0, 29)
	return entitlements.Grant{Source: entitlements.SourceOfferCode, ExternalID: GrantKey("ABCDEFGHJKMN", "u1"),
		Tier: entitlements.TierPro, Status: status, PeriodEnd: &end}
}

func TestPrimaryRedeem_GrantsThroughTheLedgerOnly(t *testing.T) {
	t.Parallel()
	ledger := &fakeLedger{now: primaryNow}
	store, auth0 := primaryStore(t), &fakeTierSync{err: errors.New("auth0 down")}

	rec := redeemPrimary(t, ledger, primaryCodes(false), store, auth0)

	var resp struct{ Tier, ExpiresAt string }
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &resp) != nil || resp.Tier != "Pro" || resp.ExpiresAt == "" {
		t.Fatalf("status = %d %s", rec.Code, rec.Body)
	}
	if store.saveCalls != 0 || len(ledger.grants) != 1 || auth0.gotTier != "Pro" {
		t.Errorf("saves = %d, grants = %+v, auth0 = %q", store.saveCalls, ledger.grants, auth0.gotTier)
	}
}

func TestPrimaryRedeem_LedgerFailureFailsTheRequest(t *testing.T) {
	t.Parallel()
	rec := redeemPrimary(t, &fakeLedger{now: primaryNow, err: errors.New("down")}, primaryCodes(false), primaryStore(t), &fakeTierSync{})
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d", rec.Code)
	}
}

func TestPrimaryHeal(t *testing.T) {
	t.Parallel()
	personal := offerGrant(entitlements.StatusActive)
	personal.Source, personal.ExternalID, personal.Tier = entitlements.SourceApple, "o1", entitlements.TierPersonal
	for name, tc := range map[string]struct {
		grants []entitlements.Grant
		status int
		count  int
	}{
		"repairs a lost write":          {nil, http.StatusOK, 1},
		"already granted":               {[]entitlements.Grant{offerGrant(entitlements.StatusActive)}, http.StatusOK, 1},
		"never resurrects a revocation": {[]entitlements.Grant{offerGrant(entitlements.StatusRevoked)}, http.StatusConflict, 1},
		"on another paid plan":          {[]entitlements.Grant{personal}, http.StatusConflict, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ledger := &fakeLedger{now: primaryNow, grants: tc.grants}
			ledger.cache = entitlements.Project(entitlements.Cache{}, tc.grants, primaryNow)

			rec := redeemPrimary(t, ledger, primaryCodes(true), primaryStore(t), &fakeTierSync{})

			if rec.Code != tc.status || len(ledger.grants) != tc.count {
				t.Errorf("status = %d %s, grants = %+v", rec.Code, rec.Body, ledger.grants)
			}
		})
	}
}
