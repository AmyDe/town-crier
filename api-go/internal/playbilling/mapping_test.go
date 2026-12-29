package playbilling

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
)

var verifyOrigin = Origin{Source: entitlements.EventSourceGoogle, EventType: "verify_play"}

func (f *fixture) apply(t *testing.T, token string, origin Origin) Applied {
	t.Helper()
	got, err := f.svc.ApplySubscription(context.Background(), token, origin, userID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func (f *fixture) applyLifetime(t *testing.T, token string, origin Origin) Applied {
	t.Helper()
	got, err := f.svc.ApplyLifetime(context.Background(), token, origin, userID)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestApplySubscription_States(t *testing.T) {
	t.Parallel()
	future, past := testNow.AddDate(0, 1, 0), testNow.AddDate(0, 0, -2)
	for name, tc := range map[string]struct {
		state     string
		expiry    time.Time
		revoked   entitlements.RevokeReason
		status    entitlements.Status
		reason    entitlements.RevokeReason
		autoRenew bool
		access    State
	}{
		"active":                      {state: stateActive, expiry: future, status: entitlements.StatusActive, autoRenew: true, access: StateActive},
		"grace":                       {state: stateGrace, expiry: future, status: entitlements.StatusGrace, autoRenew: true, access: StateActive},
		"on hold":                     {state: stateOnHold, expiry: past, status: entitlements.StatusExpired, autoRenew: true, access: StateInactive},
		"paused":                      {state: statePaused, expiry: past, status: entitlements.StatusExpired, autoRenew: true, access: StateInactive},
		"canceled, paid":              {state: stateCanceled, expiry: future, status: entitlements.StatusActive, access: StateActive},
		"canceled, over":              {state: stateCanceled, expiry: past, status: entitlements.StatusExpired, access: StateInactive},
		"expired":                     {state: stateExpired, expiry: past, status: entitlements.StatusExpired, access: StateInactive},
		"expired, revoked":            {state: stateExpired, expiry: past, revoked: entitlements.RevokeRevoke, status: entitlements.StatusRevoked, reason: entitlements.RevokeRevoke, access: StateInactive},
		"active, revoke flag ignored": {state: stateActive, expiry: future, revoked: entitlements.RevokeRevoke, status: entitlements.StatusActive, autoRenew: true, access: StateActive},
	} {
		f := newFixture(t)
		s := activeSub(ProductPro, "monthly")
		s.State, s.Items[0].ExpiryTime = tc.state, tc.expiry
		s.Items[0].AutoRenew = tc.state == stateActive || tc.state == stateGrace
		f.play.subs["tok"] = s
		origin := verifyOrigin
		origin.Revoked = tc.revoked

		got := f.apply(t, "tok", origin)

		g := f.ledger.grant("tok")
		if g.Source != entitlements.SourceGoogle || g.Status != tc.status || g.RevokeReason != tc.reason || g.AutoRenew != tc.autoRenew || got.State != tc.access {
			t.Errorf("%s: grant = %s %s %s renew=%v, state = %s", name, g.Source, g.Status, g.RevokeReason, g.AutoRenew, got.State)
		}
		if g.ProductID != PlanProMonthly || g.Tier != entitlements.TierPro || g.BillingInterval != entitlements.IntervalMonth ||
			g.PeriodEnd == nil || !g.PeriodEnd.Equal(tc.expiry) || g.PurchasedAt == nil || !g.LastEventAt.Equal(testNow) {
			t.Errorf("%s: grant = %+v", name, g)
		}
		if tc.state == stateGrace && (g.GraceUntil == nil || !g.GraceUntil.Equal(tc.expiry)) {
			t.Errorf("%s: grace until = %v", name, g.GraceUntil)
		}
		if tc.state != stateGrace && g.GraceUntil != nil {
			t.Errorf("%s: grace until = %v, want none", name, g.GraceUntil)
		}
	}
}

func TestApplySubscription_GraceKeepsTheEarlierPeriodEnd(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := activeSub(ProductPersonal, "monthly")
	due := testNow.Add(-time.Hour)
	s.Items[0].ExpiryTime = due
	f.play.subs["tok"] = s
	f.apply(t, "tok", verifyOrigin)

	s.State, s.Items[0].ExpiryTime = stateGrace, testNow.AddDate(0, 0, 7)
	f.play.subs["tok"] = s
	f.apply(t, "tok", verifyOrigin)

	g := f.ledger.grant("tok")
	if !g.PeriodEnd.Equal(due) || g.GraceUntil == nil || !g.GraceUntil.Equal(testNow.AddDate(0, 0, 7)) {
		t.Errorf("period end = %v, grace = %v", g.PeriodEnd, g.GraceUntil)
	}
}

func TestApplySubscription_RevokedStaysRevokedAndHadTrialSticks(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := activeSub(ProductPro, "annual")
	s.Items[0].FreeTrial = true
	f.play.subs["tok"] = s
	f.apply(t, "tok", verifyOrigin)
	if g := f.ledger.grant("tok"); !g.InTrial || !g.HadTrial || g.ProductID != PlanProAnnual {
		t.Fatalf("trial grant = %+v", g)
	}

	s.Items[0].FreeTrial = false
	f.play.subs["tok"] = s
	f.apply(t, "tok", verifyOrigin)
	if g := f.ledger.grant("tok"); g.InTrial || !g.HadTrial {
		t.Fatalf("converted grant = %+v", g)
	}

	s.State = stateExpired
	f.play.subs["tok"] = s
	origin := verifyOrigin
	origin.Revoked = entitlements.RevokeDispute
	f.apply(t, "tok", origin)
	s.State, s.AckPending = stateActive, true
	f.play.subs["tok"] = s
	got := f.apply(t, "tok", verifyOrigin)

	g := f.ledger.grant("tok")
	if g.Status != entitlements.StatusRevoked || g.RevokeReason != entitlements.RevokeDispute || got.State != StateInactive {
		t.Errorf("grant = %+v", g)
	}
	if got.Acknowledged || len(f.play.did("ack")) != 2 {
		t.Errorf("acknowledged a revoked grant: %v", f.play.calls)
	}
}

func TestApplySubscription_DeferredDowngradeAndTies(t *testing.T) {
	t.Parallel()
	later := testNow.AddDate(0, 1, 0)
	for name, tc := range map[string]struct {
		items     []LineItem
		plan      string
		autoRenew bool
	}{
		"deferred": {[]LineItem{
			{ProductID: ProductPro, BasePlanID: "monthly", ExpiryTime: later, DeferredReplacement: true},
			{ProductID: ProductPersonal, BasePlanID: "monthly"},
		}, PlanProMonthly, true},
		"tie goes to the higher tier": {[]LineItem{
			{ProductID: ProductPersonal, BasePlanID: "monthly", ExpiryTime: later},
			{ProductID: ProductPro, BasePlanID: "monthly", ExpiryTime: later},
		}, PlanProMonthly, false},
		"latest expiry wins": {[]LineItem{
			{ProductID: ProductPro, BasePlanID: "monthly", ExpiryTime: testNow.Add(time.Hour)},
			{ProductID: ProductPersonal, BasePlanID: "monthly", ExpiryTime: later, AutoRenew: true},
		}, PlanPersonalMonthly, true},
		"unknown product not entitled": {[]LineItem{
			{ProductID: "new.thing", BasePlanID: "monthly"},
			{ProductID: ProductPersonal, BasePlanID: "monthly", ExpiryTime: later},
		}, PlanPersonalMonthly, false},
	} {
		f := newFixture(t)
		s := activeSub(ProductPro, "monthly")
		s.Items = tc.items
		f.play.subs["tok"] = s

		f.apply(t, "tok", verifyOrigin)

		if g := f.ledger.grant("tok"); g.ProductID != tc.plan || g.AutoRenew != tc.autoRenew {
			t.Errorf("%s: %s renew=%v", name, g.ProductID, g.AutoRenew)
		}
	}
}

func TestApplySubscription_Rejections(t *testing.T) {
	t.Parallel()
	unknown := activeSub("new.thing", "monthly")
	unknownPlan := activeSub(ProductPro, "weekly")
	empty := activeSub(ProductPro, "monthly")
	empty.Items = nil
	test := activeSub(ProductPro, "monthly")
	test.Test = true

	for name, tc := range map[string]struct {
		sub    *Subscription
		fail   error
		reason Rejection
		alerts int
	}{
		"unknown product":   {sub: &unknown, reason: RejectionUnknownProduct, alerts: 1},
		"unknown base plan": {sub: &unknownPlan, reason: RejectionUnknownProduct, alerts: 1},
		"no line items":     {sub: &empty, reason: RejectionUnknownProduct, alerts: 1},
		"test purchase":     {sub: &test, reason: RejectionTestPurchase},
		"missing":           {reason: RejectionMissing},
		"refused":           {fail: ErrRejected, reason: RejectionRefused},
	} {
		f := newFixture(t)
		if tc.sub != nil {
			f.play.subs["tok"] = *tc.sub
		}
		f.play.failOn["get tok"] = tc.fail

		f.apply(t, "tok", verifyOrigin)
		got := f.apply(t, "tok", verifyOrigin)

		if got.Outcome != entitlements.OutcomeRejected || got.Rejection != tc.reason || got.UserID != "" || got.Acknowledged {
			t.Errorf("%s: %+v", name, got)
		}
		if len(f.ledger.grants) != 0 || len(f.play.did("ack")) != 0 || len(f.notify.alerts) != tc.alerts {
			t.Errorf("%s: grants = %d, acks = %v, alerts = %v", name, len(f.ledger.grants), f.play.did("ack"), f.notify.alerts)
		}
	}
}

func TestApplySubscription_AllowedTestPurchase(t *testing.T) {
	t.Parallel()
	f := newFixture(t, Config{AllowTestPurchases: true})
	s := activeSub(ProductPro, "monthly")
	s.Test = true
	f.play.subs["tok"] = s

	if got := f.apply(t, "tok", verifyOrigin); got.State != StateActive || !got.Acknowledged {
		t.Errorf("applied = %+v", got)
	}
}

func TestApplySubscription_FailuresAreReturnedForRetry(t *testing.T) {
	t.Parallel()
	unspecified := activeSub(ProductPro, "monthly")
	unspecified.State = "SUBSCRIPTION_STATE_UNSPECIFIED"
	unheardOf := activeSub(ProductPro, "monthly")
	unheardOf.State = "SUBSCRIPTION_STATE_NEW"
	noExpiry := activeSub(ProductPro, "monthly")
	noExpiry.Items[0].ExpiryTime = time.Time{}

	for name, s := range map[string]Subscription{"unspecified": unspecified, "unknown": unheardOf, "active without expiry": noExpiry} {
		f := newFixture(t)
		f.play.subs["tok"] = s
		_, err := f.svc.ApplySubscription(context.Background(), "tok", verifyOrigin, userID)
		if !errors.Is(err, ErrUnavailable) || len(f.ledger.grants) != 0 {
			t.Errorf("%s: err = %v, grants = %d", name, err, len(f.ledger.grants))
		}
	}
}

func TestApplySubscription_EndedWithoutExpiry(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := activeSub(ProductPro, "monthly")
	s.State, s.Items[0].ExpiryTime = stateExpired, time.Time{}
	f.play.subs["tok"] = s
	if got := f.apply(t, "tok", verifyOrigin); got.State != StateInactive || len(f.ledger.grants) != 0 {
		t.Fatalf("new token: %+v, grants = %d", got, len(f.ledger.grants))
	}

	s = activeSub(ProductPro, "monthly")
	f.play.subs["tok"] = s
	f.apply(t, "tok", verifyOrigin)
	end := s.Items[0].ExpiryTime
	s.State, s.Items = stateExpired, []LineItem{{ProductID: ProductPro, BasePlanID: "monthly"}}
	f.play.subs["tok"] = s
	f.apply(t, "tok", verifyOrigin)

	if g := f.ledger.grant("tok"); g.Status != entitlements.StatusExpired || !g.PeriodEnd.Equal(end) {
		t.Errorf("grant = %+v", g)
	}
}

func TestApplySubscription_PendingWritesNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := activeSub(ProductPro, "monthly")
	s.State, s.Items[0].ExpiryTime = statePending, time.Time{}
	f.play.subs["tok"] = s

	got := f.apply(t, "tok", verifyOrigin)

	if got.State != StatePending || got.Outcome != entitlements.OutcomeIgnored || got.UserID != userID || got.Acknowledged {
		t.Errorf("applied = %+v", got)
	}
	if len(f.ledger.grants) != 0 || len(f.play.did("ack")) != 0 || len(f.web.settled) != 0 {
		t.Errorf("grants = %d, calls = %v", len(f.ledger.grants), f.play.calls)
	}
}

func TestApplyLifetime_States(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	p := boughtLifetime()
	p.State = purchasePending
	f.play.products["tok"] = p
	if got := f.applyLifetime(t, "tok", verifyOrigin); got.State != StatePending || len(f.ledger.grants) != 0 || got.Acknowledged {
		t.Fatalf("pending: %+v", got)
	}

	p.State = purchaseCancelled
	f.play.products["tok"] = p
	if got := f.applyLifetime(t, "tok", verifyOrigin); got.State != StateInactive || len(f.ledger.grants) != 0 {
		t.Fatalf("cancelled before purchase must not create: %+v", got)
	}

	f.play.products["tok"] = boughtLifetime()
	got := f.applyLifetime(t, "tok", verifyOrigin)
	g := f.ledger.grant("tok")
	if got.State != StateActive || !got.Acknowledged || g.Source != entitlements.SourceGoogleLifetime ||
		g.ProductID != PlanProLifetime || g.BillingInterval != entitlements.IntervalLifetime || g.Tier != entitlements.TierPro ||
		g.PeriodEnd != nil || g.PurchasedAt == nil || !g.PurchasedAt.Equal(testNow.AddDate(0, 0, -1)) {
		t.Fatalf("bought: %+v, grant = %+v", got, g)
	}
	if acks := f.play.did("ack"); len(acks) != 1 || acks[0] != "ack "+ProductLifetime+" tok" {
		t.Errorf("acks = %v", acks)
	}

	f.play.products["tok"] = p
	f.applyLifetime(t, "tok", verifyOrigin)
	if g := f.ledger.grant("tok"); g.Status != entitlements.StatusRevoked || g.RevokeReason != entitlements.RevokeRevoke {
		t.Errorf("cancelled: %+v", g)
	}
}

func TestApplyLifetime_VoidReasonAndRejections(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.play.products["tok"] = boughtLifetime()
	f.applyLifetime(t, "tok", verifyOrigin)
	p := boughtLifetime()
	p.State = purchaseCancelled
	f.play.products["tok"] = p
	origin := verifyOrigin
	origin.Revoked = entitlements.RevokeRefund
	f.applyLifetime(t, "tok", origin)
	if g := f.ledger.grant("tok"); g.RevokeReason != entitlements.RevokeRefund {
		t.Errorf("reason = %s", g.RevokeReason)
	}

	wrong := boughtLifetime()
	wrong.ProductIDs = []string{"new.thing"}
	f.play.products["other"] = wrong
	if got := f.applyLifetime(t, "other", verifyOrigin); got.Rejection != RejectionUnknownProduct {
		t.Errorf("unknown product: %+v", got)
	}
	test := boughtLifetime()
	test.Test = true
	f.play.products["test"] = test
	if got := f.applyLifetime(t, "test", verifyOrigin); got.Rejection != RejectionTestPurchase {
		t.Errorf("test purchase: %+v", got)
	}
	bad := boughtLifetime()
	bad.State = "PURCHASE_STATE_UNSPECIFIED"
	f.play.products["bad"] = bad
	if _, err := f.svc.ApplyLifetime(context.Background(), "bad", verifyOrigin, userID); !errors.Is(err, ErrUnavailable) {
		t.Errorf("unknown state: %v", err)
	}
}
