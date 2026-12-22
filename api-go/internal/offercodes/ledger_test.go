package offercodes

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

	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

type spyLedger struct {
	err     error
	userIDs []string
	changes []entitlements.Change
}

func (s *spyLedger) Apply(_ context.Context, userID string, changes ...entitlements.Change) (entitlements.Result, error) {
	s.userIDs = append(s.userIDs, userID)
	s.changes = append(s.changes, changes...)
	return entitlements.Result{}, s.err
}

func (s *spyLedger) ApplyFunc(context.Context, string, entitlements.Builder) (entitlements.Result, error) {
	return entitlements.Result{}, s.err
}

func (s *spyLedger) Record(context.Context, entitlements.Event) (entitlements.Outcome, error) {
	return "", s.err
}

func (s *spyLedger) Owner(context.Context, string, ...entitlements.Source) (string, error) {
	return "", s.err
}

var ledgerNow = time.Date(2026, 6, 10, 12, 0, 0, 0, time.UTC)

func redeemWithLedger(t *testing.T, ledger *spyLedger, codes codeStore, store profileStore, auth0 tierSync) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Routes(mux, codes, store, auth0, &spyNotifier{}, func() time.Time { return ledgerNow }, slog.New(slog.DiscardHandler),
		WithShadow(entitlements.NewShadow(ledger, slog.New(slog.DiscardHandler))))
	req := httptest.NewRequestWithContext(auth.WithSubject(context.Background(), "auth0|u1"),
		http.MethodPost, "/v1/offer-codes/redeem", strings.NewReader(`{"code":"ABCDEFGHJKMN"}`))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func requireRedeemChange(t *testing.T, ledger *spyLedger, eventType string, eventAt, periodEnd time.Time) {
	t.Helper()
	if len(ledger.changes) != 1 || !reflect.DeepEqual(ledger.userIDs, []string{"auth0|u1"}) {
		t.Fatalf("users = %v, changes = %+v", ledger.userIDs, ledger.changes)
	}
	c := ledger.changes[0]
	wantEvent := entitlements.Event{Source: entitlements.EventSourceOfferCode, EventType: eventType}
	if c.Source != entitlements.SourceOfferCode || c.ExternalID != "ABCDEFGHJKMN:auth0|u1" || !c.EventAt.Equal(eventAt) ||
		!reflect.DeepEqual(c.Event, wantEvent) {
		t.Errorf("change = %+v", c)
	}
	want := &entitlements.Grant{Tier: entitlements.TierPro, Status: entitlements.StatusActive, PeriodEnd: &periodEnd}
	if got := c.Mutate(nil); !reflect.DeepEqual(got, want) {
		t.Errorf("grant = %+v, want %+v", got, want)
	}
}

func TestRedeem_ShadowWritesTheGrant(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{}

	redeemWithLedger(t, ledger, seededCode(t), &fakeProfileStore{profile: freeProfile(t)}, &fakeTierSync{})

	requireRedeemChange(t, ledger, "redeem", ledgerNow, ledgerNow.AddDate(0, 0, 30))
}

func TestRedeem_ShadowWritesEvenWhenAuth0Fails(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{}

	redeemWithLedger(t, ledger, seededCode(t), &fakeProfileStore{profile: freeProfile(t)}, &fakeTierSync{err: errors.New("down")})

	requireRedeemChange(t, ledger, "redeem", ledgerNow, ledgerNow.AddDate(0, 0, 30))
}

func TestRedeem_ShadowSkipsAFailedSave(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{}

	rec := redeemWithLedger(t, ledger, seededCode(t), &fakeProfileStore{profile: freeProfile(t), saveErr: errors.New("down")}, &fakeTierSync{})

	if rec.Code != http.StatusInternalServerError || len(ledger.changes) != 0 {
		t.Errorf("status = %d, changes = %+v", rec.Code, ledger.changes)
	}
}

func TestRedeem_LedgerFailureLeavesTheResponseUnchanged(t *testing.T) {
	t.Parallel()
	on, off := &fakeProfileStore{profile: freeProfile(t)}, &fakeProfileStore{profile: freeProfile(t)}

	got := redeemWithLedger(t, &spyLedger{err: errors.New("down")}, seededCode(t), on, &fakeTierSync{})
	want := serveRedeem(t, seededCode(t), off, &fakeTierSync{}, ledgerNow, `{"code":"ABCDEFGHJKMN"}`)

	if got.Code != want.Code || got.Body.String() != want.Body.String() || !reflect.DeepEqual(on.saved, off.saved) {
		t.Errorf("got %d %s, want %d %s", got.Code, got.Body, want.Code, want.Body)
	}
}

func redeemedCode(t *testing.T, at time.Time) *fakeCodeStore {
	t.Helper()
	codes := seededCode(t)
	if err := codes.RedeemWithCAS(context.Background(), "ABCDEFGHJKMN", "auth0|u1", at); err != nil {
		t.Fatal(err)
	}
	return codes
}

func TestHeal_ShadowEventTime(t *testing.T) {
	t.Parallel()
	redeemedAt := ledgerNow.Add(-24 * time.Hour)
	expiry := redeemedAt.AddDate(0, 0, 30)

	t.Run("activated the profile", func(t *testing.T) {
		t.Parallel()
		ledger := &spyLedger{}
		redeemWithLedger(t, ledger, redeemedCode(t, redeemedAt), &fakeProfileStore{profile: freeProfile(t)}, &fakeTierSync{})
		requireRedeemChange(t, ledger, "heal", ledgerNow, expiry)
	})

	t.Run("no profile change", func(t *testing.T) {
		t.Parallel()
		ledger := &spyLedger{}
		profile := freeProfile(t)
		profile.ActivateSubscription(profiles.TierPro, expiry)
		redeemWithLedger(t, ledger, redeemedCode(t, redeemedAt), &fakeProfileStore{profile: profile}, &fakeTierSync{})
		requireRedeemChange(t, ledger, "heal", redeemedAt, expiry)
	})

	t.Run("refused", func(t *testing.T) {
		t.Parallel()
		ledger := &spyLedger{}
		profile := freeProfile(t)
		profile.ActivateSubscription(profiles.TierPersonal, ledgerNow.AddDate(1, 0, 0))
		rec := redeemWithLedger(t, ledger, redeemedCode(t, redeemedAt), &fakeProfileStore{profile: profile}, &fakeTierSync{})
		if rec.Code != http.StatusConflict || len(ledger.changes) != 0 {
			t.Errorf("status = %d, changes = %+v", rec.Code, ledger.changes)
		}
	})
}
