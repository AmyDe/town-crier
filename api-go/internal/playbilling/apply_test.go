package playbilling

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

func seedGrant(userID, externalID string, source entitlements.Source) entitlements.Grant {
	end := testNow.AddDate(0, 1, 0)
	g := entitlements.Grant{
		ID: int64(len(externalID)), UserID: userID, Source: source, ExternalID: externalID, Tier: entitlements.TierPro,
		BillingInterval: entitlements.IntervalMonth, Status: entitlements.StatusActive, PeriodEnd: &end, AutoRenew: true,
		LastEventAt: testNow.AddDate(0, 0, -1),
	}
	if source == entitlements.SourceGoogleLifetime || source == entitlements.SourceAppleLifetime || source == entitlements.SourceStripeLifetime {
		g.BillingInterval, g.PeriodEnd, g.AutoRenew = entitlements.IntervalLifetime, nil, false
	}
	return g
}

func TestOwner_FirstRuleWins(t *testing.T) {
	t.Parallel()
	const caller = otherID
	for name, tc := range map[string]struct {
		grants []entitlements.Grant
		edit   func(*Subscription)
		caller string
		want   string
	}{
		"holder of the token": {
			grants: []entitlements.Grant{seedGrant(otherID, "tok", entitlements.SourceGoogle)}, caller: userID, want: otherID,
		},
		"account id beats the linked holder": {
			grants: []entitlements.Grant{seedGrant(otherID, "old", entitlements.SourceGoogle)},
			edit:   func(s *Subscription) { s.LinkedToken = "old" }, caller: otherID, want: userID,
		},
		"holder of the linked token": {
			grants: []entitlements.Grant{seedGrant(userID, "old", entitlements.SourceGoogle)},
			edit:   func(s *Subscription) { s.AccountID, s.LinkedToken = "", "old" }, caller: caller, want: userID,
		},
		"expired account id": {
			edit: func(s *Subscription) { s.AccountID, s.ExpiredAccountID = "", userToken }, caller: caller, want: userID,
		},
		"holder of the expired token": {
			grants: []entitlements.Grant{seedGrant(userID, "gone", entitlements.SourceGoogle)},
			edit:   func(s *Subscription) { s.AccountID, s.ExpiredToken = "", "gone" }, caller: caller, want: userID,
		},
		"the caller when the account was deleted": {
			edit: func(s *Subscription) { s.AccountID = "33333333-3333-4333-8333-333333333333" }, caller: caller, want: otherID,
		},
		"the caller when there is no id": {edit: func(s *Subscription) { s.AccountID = "" }, caller: caller, want: otherID},
		"nobody":                         {edit: func(s *Subscription) { s.AccountID = "" }},
	} {
		f := newFixture(t)
		f.ledger.grants = tc.grants
		s := activeSub(ProductPro, "monthly")
		if tc.edit != nil {
			tc.edit(&s)
		}
		f.play.subs["tok"] = s

		got, err := f.svc.ApplySubscription(context.Background(), "tok", verifyOrigin, tc.caller)
		if err != nil {
			t.Fatal(err)
		}

		if got.UserID != tc.want {
			t.Errorf("%s: owner = %q, want %q", name, got.UserID, tc.want)
		}
		if tc.want == "" {
			if got.Outcome != entitlements.OutcomeNoUser || len(f.ledger.grants) != len(tc.grants) || len(f.play.did("ack")) != 0 {
				t.Errorf("%s: %+v, calls = %v", name, got, f.play.calls)
			}
			continue
		}
		if f.ledger.grant("tok").UserID != tc.want || !got.Acknowledged {
			t.Errorf("%s: grant owner = %q, %+v", name, f.ledger.grant("tok").UserID, got)
		}
	}
}

func TestApply_NoOwnerAlertsOncePerToken(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := activeSub(ProductPro, "monthly")
	s.AccountID = ""
	f.play.subs["tok"] = s

	for range 2 {
		if _, err := f.svc.ApplySubscription(context.Background(), "tok", verifyOrigin, ""); err != nil {
			t.Fatal(err)
		}
	}

	if !slices.Equal(f.notify.alerts, []subscriptionevents.AlertKind{subscriptionevents.AlertNoUser}) {
		t.Errorf("alerts = %v", f.notify.alerts)
	}
}

func TestApply_ClaimRaceGoesToTheWinner(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.play.subs["tok"] = activeSub(ProductPro, "monthly")
	f.ledger.claimed = func() {
		f.ledger.grants = append(f.ledger.grants, seedGrant(otherID, "tok", entitlements.SourceGoogle))
	}

	got := f.apply(t, "tok", verifyOrigin)

	if got.UserID != otherID {
		t.Errorf("owner = %q", got.UserID)
	}
}

func TestApply_NotifiesSyncsAndAcknowledges(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.play.subs["tok"] = activeSub(ProductPersonal, "monthly")

	got := f.apply(t, "tok", verifyOrigin)
	again := f.apply(t, "tok", verifyOrigin)

	if !got.Acknowledged || !got.AcknowledgedNow || !again.Acknowledged || again.AcknowledgedNow {
		t.Errorf("first = %+v, second = %+v", got, again)
	}
	if acks := f.play.did("ack"); !slices.Equal(acks, []string{"ack " + ProductPersonal + " tok"}) {
		t.Errorf("acks = %v", acks)
	}
	if !slices.Equal(f.auth0.synced, []string{"u1 Personal", "u1 Personal"}) {
		t.Errorf("auth0 = %v", f.auth0.synced)
	}
	if !slices.Equal(f.notify.changes, []string{"google_play paid_started monthly"}) {
		t.Errorf("changes = %v", f.notify.changes)
	}
}

func TestApply_AcknowledgeFailureKeepsTheGrant(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.play.subs["tok"] = activeSub(ProductPro, "monthly")
	f.play.failOn["ack "+ProductPro+" tok"] = ErrUnavailable

	got := f.apply(t, "tok", verifyOrigin)

	if got.Acknowledged || !got.AckFailed || got.State != StateActive {
		t.Errorf("applied = %+v", got)
	}
}

func TestApply_Auth0FailureIsReturned(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.play.subs["tok"] = activeSub(ProductPro, "monthly")
	f.auth0.err = errors.New("auth0 down")

	if _, err := f.svc.ApplySubscription(context.Background(), "tok", verifyOrigin, userID); err == nil {
		t.Fatal("want the error")
	}
}

func TestApply_LinkedPurchase(t *testing.T) {
	t.Parallel()
	upgrade := func(f *fixture, state string) Applied {
		s := activeSub(ProductPro, "monthly")
		s.State, s.LinkedToken = state, "old"
		f.play.subs["new"] = s
		return f.apply(t, "new", verifyOrigin)
	}

	t.Run("same owner", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.ledger.grants = []entitlements.Grant{seedGrant(userID, "old", entitlements.SourceGoogle)}
		upgrade(f, stateActive)
		old := f.ledger.grant("old")
		if old.Status != entitlements.StatusExpired || old.AutoRenew || old.GraceUntil != nil {
			t.Errorf("old = %+v", old)
		}
		if !slices.Equal(f.ledger.writes, []string{userID}) {
			t.Errorf("writes = %v, want one", f.ledger.writes)
		}
		if f.ledger.events[0].GrantExternalID != "new" {
			t.Errorf("the new grant must be written first: %v", f.ledger.events[0].GrantExternalID)
		}
	})
	t.Run("different owner", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.ledger.grants = []entitlements.Grant{seedGrant(otherID, "old", entitlements.SourceGoogle)}
		upgrade(f, stateActive)
		if old := f.ledger.grant("old"); old.Status != entitlements.StatusExpired || old.UserID != otherID {
			t.Errorf("old = %+v", old)
		}
		if !slices.Equal(f.ledger.writes, []string{userID, otherID}) || !slices.Contains(f.auth0.synced, otherID+" Free") {
			t.Errorf("writes = %v, auth0 = %v", f.ledger.writes, f.auth0.synced)
		}
	})
	t.Run("pending upgrade keeps the old plan", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.ledger.grants = []entitlements.Grant{seedGrant(userID, "old", entitlements.SourceGoogle)}
		upgrade(f, statePending)
		upgrade(f, stateOnHold)
		if old := f.ledger.grant("old"); old.Status != entitlements.StatusActive || !old.AutoRenew {
			t.Errorf("old = %+v", old)
		}
	})
	t.Run("revoked linked grant is left alone", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		g := seedGrant(userID, "old", entitlements.SourceGoogle)
		g.Status, g.RevokeReason = entitlements.StatusRevoked, entitlements.RevokeRefund
		f.ledger.grants = []entitlements.Grant{g}
		upgrade(f, stateActive)
		if old := f.ledger.grant("old"); old.Status != entitlements.StatusRevoked {
			t.Errorf("old = %+v", old)
		}
	})
	t.Run("cancelled pending purchase re-reads the linked token", func(t *testing.T) {
		t.Parallel()
		f := newFixture(t)
		f.play.subs["old"] = activeSub(ProductPersonal, "monthly")
		got := upgrade(f, statePurchaseCanceled)
		if got.Outcome != entitlements.OutcomeIgnored || got.State != StateInactive || got.UserID != userID {
			t.Errorf("applied = %+v", got)
		}
		if f.ledger.grant("new").ExternalID != "" || f.ledger.grant("old").Status != entitlements.StatusActive {
			t.Errorf("grants = %+v", f.ledger.grants)
		}
	})
}
