package subscriptionsweep

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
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

var ledgerNow = time.Date(2026, 6, 23, 9, 0, 0, 0, time.UTC)

func sweepWithLedger(t *testing.T, ledger *spyLedger, saver *fakeSaver, auth0 *fakeAuth0) int {
	t.Helper()
	finder := &fakeFinder{lapsed: []*profiles.UserProfile{lapsedProfile(t, "u1")}}
	h := New(finder, saver, auth0, &spyNotifier{}, slog.New(slog.DiscardHandler), func() time.Time { return ledgerNow },
		WithShadow(entitlements.NewShadow(ledger, slog.New(slog.DiscardHandler))))
	n, err := h.Run(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestSweep_ShadowExpiresLapsedGrants(t *testing.T) {
	t.Parallel()
	past, future := ledgerNow.Add(-time.Hour), ledgerNow.Add(time.Hour)
	stamp := ledgerNow.AddDate(0, -1, 0)
	grant := func(source entitlements.Source, id string, status entitlements.Status, end *time.Time) entitlements.Grant {
		return entitlements.Grant{Source: source, ExternalID: id, Status: status, PeriodEnd: end, LastEventAt: stamp}
	}
	lifetime := grant(entitlements.SourceAdmin, "forever", entitlements.StatusActive, &past)
	lifetime.BillingInterval = entitlements.IntervalLifetime
	inGrace := grant(entitlements.SourceApple, "in-grace", entitlements.StatusGrace, &past)
	inGrace.GraceUntil = &future
	ledger := &spyLedger{grants: []entitlements.Grant{
		grant(entitlements.SourceApple, "apple", entitlements.StatusActive, &past),
		grant(entitlements.SourceOfferCode, "code", entitlements.StatusGrace, &past),
		grant(entitlements.SourceAdmin, "admin", entitlements.StatusActive, &past),
		grant(entitlements.SourceAdmin, "open", entitlements.StatusActive, nil),
		grant(entitlements.SourceApple, "live", entitlements.StatusActive, &future),
		grant(entitlements.SourceStripe, "stripe", entitlements.StatusActive, &past),
		grant(entitlements.SourceApple, "revoked", entitlements.StatusRevoked, &past),
		lifetime, inGrace,
	}}

	sweepWithLedger(t, ledger, newFakeSaver(), newFakeAuth0())

	keys := make([]string, 0, 3)
	for _, c := range ledger.changes {
		keys = append(keys, c.ExternalID)
		g := ledger.grants[0]
		g.GraceUntil, g.InTrial = &past, true
		got := c.Mutate(&g)
		if got.Status != entitlements.StatusExpired || got.GraceUntil != nil || got.InTrial {
			t.Errorf("grant = %+v", got)
		}
		if !c.KeepLastEventAt || !c.EventAt.Equal(stamp) || c.Event.Source != entitlements.EventSourceReconcile ||
			c.Event.EventType != "subscription_sweep" {
			t.Errorf("change = %+v", c)
		}
	}
	if want := []string{"apple", "code", "admin"}; !reflect.DeepEqual(keys, want) {
		t.Errorf("changed = %v, want %v", keys, want)
	}
}

func TestSweep_ShadowWithNoMatchingGrantIsAuditOnly(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{}

	sweepWithLedger(t, ledger, newFakeSaver(), newFakeAuth0())

	if len(ledger.changes) != 1 || ledger.changes[0].Mutate != nil || ledger.changes[0].ExternalID != "" {
		t.Errorf("changes = %+v", ledger.changes)
	}
}

func TestSweep_ShadowFollowsTheSave(t *testing.T) {
	t.Parallel()

	saver := newFakeSaver()
	saver.saveErr["u1"] = errors.New("down")
	failedSave := &spyLedger{}
	sweepWithLedger(t, failedSave, saver, newFakeAuth0())
	if len(failedSave.userIDs) != 0 {
		t.Errorf("ledger called after a failed save: %v", failedSave.userIDs)
	}

	auth0 := newFakeAuth0()
	auth0.syncErr["u1"] = errors.New("down")
	failedSync := &spyLedger{}
	sweepWithLedger(t, failedSync, newFakeSaver(), auth0)
	if !reflect.DeepEqual(failedSync.userIDs, []string{"u1"}) {
		t.Errorf("users = %v", failedSync.userIDs)
	}
}

func TestSweep_LedgerFailureStillCountsTheDowngrade(t *testing.T) {
	t.Parallel()
	if got := sweepWithLedger(t, &spyLedger{err: errors.New("down")}, newFakeSaver(), newFakeAuth0()); got != 1 {
		t.Errorf("downgraded = %d", got)
	}
}
