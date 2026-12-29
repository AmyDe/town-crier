package playbilling

import (
	"context"
	"slices"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

func TestApply_SettlesOverlapOnlyForALiveGrant(t *testing.T) {
	t.Parallel()
	for state, want := range map[string]int{
		stateActive: 1, stateGrace: 1, stateCanceled: 1,
		statePending: 0, stateOnHold: 0, statePaused: 0, stateExpired: 0, statePurchaseCanceled: 0,
	} {
		f := newFixture(t)
		s := activeSub(ProductPro, "monthly")
		s.State = state
		f.play.subs["tok"] = s

		f.apply(t, "tok", verifyOrigin)

		if len(f.web.settled) != want {
			t.Errorf("%s: settled %d times, want %d", state, len(f.web.settled), want)
		}
	}
}

func TestApplyLifetime_StopsRenewalOfTheUsersOwnSubscription(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.play.subs["sub"] = activeSub(ProductPro, "monthly")
	f.apply(t, "sub", verifyOrigin)
	f.play.products["life"] = boughtLifetime()

	f.applyLifetime(t, "life", verifyOrigin)

	if got := f.play.did("cancel"); !slices.Equal(got, []string{"cancel sub USER_REQUESTED_STOP_RENEWALS"}) {
		t.Fatalf("cancels = %v", got)
	}
	if g := f.ledger.grant("sub"); g.AutoRenew || g.Status != entitlements.StatusActive {
		t.Errorf("subscription grant = %+v", g)
	}
	if len(f.notify.alerts) != 0 {
		t.Errorf("alerts = %v", f.notify.alerts)
	}
}

func TestSettleOverlaps_AlertsOncePerToken(t *testing.T) {
	t.Parallel()
	cancelled := seedGrant(userID, "apple", entitlements.SourceApple)
	cancelled.AutoRenew = false
	g := func(id string, s entitlements.Source) entitlements.Grant { return seedGrant(userID, id, s) }
	for name, tc := range map[string]struct {
		grants []entitlements.Grant
		alerts int
	}{
		"apple and google":             {[]entitlements.Grant{g("a", entitlements.SourceApple), g("gg", entitlements.SourceGoogle)}, 1},
		"apple lifetime and google":    {[]entitlements.Grant{g("a", entitlements.SourceAppleLifetime), g("gg", entitlements.SourceGoogle)}, 1},
		"two lifetimes":                {[]entitlements.Grant{g("a", entitlements.SourceAppleLifetime), g("gg", entitlements.SourceGoogleLifetime)}, 1},
		"two google lifetimes":         {[]entitlements.Grant{g("g", entitlements.SourceGoogleLifetime), g("gg", entitlements.SourceGoogleLifetime)}, 1},
		"apple cancelled":              {[]entitlements.Grant{cancelled, g("gg", entitlements.SourceGoogle)}, 0},
		"google alone":                 {[]entitlements.Grant{g("gg", entitlements.SourceGoogle)}, 0},
		"apple alone":                  {[]entitlements.Grant{g("a", entitlements.SourceApple)}, 0},
		"stripe is billing's to alert": {[]entitlements.Grant{g("s", entitlements.SourceStripeLifetime), g("gg", entitlements.SourceGoogleLifetime)}, 0},
	} {
		f := newFixture(t)
		f.ledger.grants = tc.grants

		for range 2 {
			if err := f.svc.SettleOverlaps(context.Background(), userID); err != nil {
				t.Fatal(err)
			}
		}

		want := slices.Repeat([]subscriptionevents.AlertKind{subscriptionevents.AlertStoreOverlap}, tc.alerts)
		if !slices.Equal(f.notify.alerts, want) {
			t.Errorf("%s: alerts = %v", name, f.notify.alerts)
		}
		if len(f.web.settled) != 2 {
			t.Errorf("%s: web billing settled %d times", name, len(f.web.settled))
		}
	}
}

func TestSettleOverlaps_WithoutWebBilling(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.svc.web = nil
	f.ledger.grants = []entitlements.Grant{
		seedGrant(userID, "s", entitlements.SourceStripeLifetime), seedGrant(userID, "gg", entitlements.SourceGoogle),
	}

	if err := f.svc.SettleOverlaps(context.Background(), userID); err != nil {
		t.Fatal(err)
	}

	if len(f.notify.alerts) != 1 {
		t.Errorf("alerts = %v", f.notify.alerts)
	}
}

func TestSettleOverlaps_ReportsAFailedCancel(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.ledger.grants = []entitlements.Grant{
		seedGrant(userID, "life", entitlements.SourceGoogleLifetime), seedGrant(userID, "sub", entitlements.SourceGoogle),
	}
	f.play.subs["sub"] = activeSub(ProductPro, "monthly")
	f.play.failOn["cancel sub USER_REQUESTED_STOP_RENEWALS"] = ErrUnavailable

	if err := f.svc.SettleOverlaps(context.Background(), userID); err == nil {
		t.Fatal("want the failure")
	}
	if !f.ledger.grant("sub").AutoRenew {
		t.Error("the grant claims renewal stopped")
	}
}
