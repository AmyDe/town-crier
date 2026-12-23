package billing

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

const day = 24 * time.Hour

// overlapping is a user paying £4.99 on Stripe, 20 of 30 days unused.
func overlapping(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	s := sub("sub_1", testPrices.ProMonthly, "active")
	f.stripe.subs["sub_1"] = s
	f.stripe.invoices = map[string]Invoice{s.LatestInvoiceID: {
		AmountPaid: 499, PeriodStart: testNow.Add(-10 * day), PeriodEnd: testNow.Add(20 * day),
	}}
	f.stripe.payments[s.LatestInvoiceID] = []string{"pi_1"}
	f.addGrant(entitlements.SourceStripe, "sub_1", func(*entitlements.Grant) {})
	return f
}

func (f *fixture) addGrant(source entitlements.Source, externalID string, change func(*entitlements.Grant)) {
	end := testNow.Add(20 * day)
	g := entitlements.Grant{
		ID: int64(len(f.ledger.grants) + 1), UserID: userID, Source: source, ExternalID: externalID,
		Tier: entitlements.TierPro, BillingInterval: entitlements.IntervalMonth,
		Status: entitlements.StatusActive, PeriodEnd: &end, AutoRenew: true,
	}
	if source == entitlements.SourceAppleLifetime || source == entitlements.SourceStripeLifetime {
		g.BillingInterval, g.PeriodEnd, g.AutoRenew = entitlements.IntervalLifetime, nil, false
	}
	change(&g)
	f.ledger.grants = append(f.ledger.grants, g)
}

func (f *fixture) eventTypes() []string {
	out := make([]string, 0, len(f.ledger.events))
	for _, e := range f.ledger.events {
		out = append(out, e.EventType)
	}
	return out
}

func (f *fixture) detail(eventType string) string {
	for _, e := range f.ledger.events {
		if e.EventType == eventType {
			return string(e.Detail)
		}
	}
	return ""
}

func TestAppleActivated_CancelsAndRefundsTheUnusedPart(t *testing.T) {
	t.Parallel()
	for _, apple := range []entitlements.Source{entitlements.SourceApple, entitlements.SourceAppleLifetime} {
		t.Run(string(apple), func(t *testing.T) {
			t.Parallel()
			f := overlapping(t)
			f.addGrant(apple, "apple_1", func(*entitlements.Grant) {})

			f.svc.AppleActivated(context.Background(), userID)

			if got := f.stripe.did("cancel"); !slices.Equal(got, []string{"cancel sub_1"}) {
				t.Errorf("cancels = %v", got)
			}
			if got := f.stripe.did("refund"); !slices.Equal(got, []string{"refund pi_1 332"}) {
				t.Errorf("refunds = %v, want floor(499*20/30)", got)
			}
			g := f.ledger.grant("sub_1")
			if g.Status != entitlements.StatusRevoked || g.RevokeReason != entitlements.RevokeOverlapApple {
				t.Errorf("grant = %s %s", g.Status, g.RevokeReason)
			}
			if got := f.detail("overlap_refund"); got != `{"reason":"overlap_apple","refundPence":332}` {
				t.Errorf("detail = %s", got)
			}
			if !slices.Equal(f.notify.alerts, []subscriptionevents.AlertKind{subscriptionevents.AlertOverlapCancelled}) {
				t.Errorf("alerts = %v", f.notify.alerts)
			}

			f.svc.AppleActivated(context.Background(), userID)
			if got := f.stripe.did("refund"); len(got) != 1 {
				t.Errorf("repeat refunds = %v", got)
			}
		})
	}
}

func TestAppleActivated_LeavesStripeAloneForAppleThatWillNotRenew(t *testing.T) {
	t.Parallel()
	f := overlapping(t)
	f.addGrant(entitlements.SourceApple, "apple_1", func(g *entitlements.Grant) { g.AutoRenew = false })

	f.svc.AppleActivated(context.Background(), userID)
	if len(f.stripe.calls) != 0 {
		t.Fatalf("stripe calls = %v", f.stripe.calls)
	}

	f.ledger.grants[1].AutoRenew = true
	f.svc.AppleActivated(context.Background(), userID)
	if got := f.stripe.did("cancel"); len(got) != 1 {
		t.Errorf("cancels after auto-renew returns = %v", got)
	}
}

func TestAppleActivated_NoStripeGrantMakesNoStripeCall(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.addGrant(entitlements.SourceApple, "apple_1", func(*entitlements.Grant) {})

	f.svc.AppleActivated(context.Background(), userID)

	if len(f.stripe.calls) != 0 || len(f.ledger.events) != 0 {
		t.Errorf("calls = %v, events = %v", f.stripe.calls, f.eventTypes())
	}
}

func TestAppleActivated_NoRefundWhenNothingUnused(t *testing.T) {
	t.Parallel()
	cases := map[string]Invoice{
		"trial":        {AmountPaid: 0, PeriodStart: testNow.Add(-day), PeriodEnd: testNow.Add(6 * day)},
		"under 1p":     {AmountPaid: 499, PeriodStart: testNow.Add(-30 * day), PeriodEnd: testNow.Add(time.Second)},
		"period ended": {AmountPaid: 499, PeriodStart: testNow.Add(-30 * day), PeriodEnd: testNow.Add(-time.Hour)},
	}
	for name, inv := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := overlapping(t)
			f.stripe.invoices["in_sub_1"] = inv
			f.addGrant(entitlements.SourceApple, "apple_1", func(*entitlements.Grant) {})

			f.svc.AppleActivated(context.Background(), userID)

			if got := f.stripe.did("refund"); len(got) != 0 {
				t.Errorf("refunds = %v", got)
			}
			if f.ledger.grant("sub_1").Status != entitlements.StatusRevoked {
				t.Error("grant not revoked")
			}
		})
	}
}

func TestUnusedPence_ClampsToTheInvoice(t *testing.T) {
	t.Parallel()
	inv := Invoice{AmountPaid: 499, PeriodStart: testNow, PeriodEnd: testNow.Add(30 * day)}
	if got := unusedPence(inv, testNow.Add(-day)); got != 499 {
		t.Errorf("before the period = %d, want 499", got)
	}
}

func TestAppleActivated_AStripeLifetimeIsAlertedOnceAndNeverRefunded(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.addGrant(entitlements.SourceStripeLifetime, "pi_life", func(*entitlements.Grant) {})
	f.addGrant(entitlements.SourceApple, "apple_1", func(*entitlements.Grant) {})

	f.svc.AppleActivated(context.Background(), userID)
	f.svc.AppleActivated(context.Background(), userID)

	if len(f.stripe.calls) != 0 {
		t.Errorf("stripe calls = %v", f.stripe.calls)
	}
	if !slices.Equal(f.notify.alerts, []subscriptionevents.AlertKind{subscriptionevents.AlertOverlapLifetime}) {
		t.Errorf("alerts = %v", f.notify.alerts)
	}
}

func TestAppleActivated_AFailureIsAuditedAndTheRetryRefundsOnce(t *testing.T) {
	t.Parallel()
	for _, step := range []string{"cancel", "invoice", "refund"} {
		t.Run(step, func(t *testing.T) {
			t.Parallel()
			f := overlapping(t)
			f.addGrant(entitlements.SourceApple, "apple_1", func(*entitlements.Grant) {})
			f.stripe.failOn = map[string]error{step: errors.New("stripe down")}

			f.svc.AppleActivated(context.Background(), userID)

			if !slices.Contains(f.eventTypes(), "overlap_failed") {
				t.Errorf("events = %v", f.eventTypes())
			}
			if !slices.Equal(f.notify.alerts, []subscriptionevents.AlertKind{subscriptionevents.AlertOverlapFailed}) {
				t.Errorf("alerts = %v", f.notify.alerts)
			}
			if f.ledger.grant("sub_1").Status != entitlements.StatusActive {
				t.Error("grant must stay live until the refund is done")
			}

			f.stripe.failOn = nil
			f.svc.AppleActivated(context.Background(), userID)
			if f.stripe.refunded["pi_1"] != 332 {
				t.Errorf("refunded = %d, want 332", f.stripe.refunded["pi_1"])
			}
		})
	}
}

func TestWebhook_DeletedAfterAFailedRefundStillRefunds(t *testing.T) {
	t.Parallel()
	f := overlapping(t)
	f.addGrant(entitlements.SourceApple, "apple_1", func(*entitlements.Grant) {})
	f.stripe.failOn = map[string]error{"refund": errors.New("stripe down")}
	f.svc.AppleActivated(context.Background(), userID)
	f.stripe.failOn = nil

	if code := f.deliver(t, "evt_1", eventSubscriptionDeleted, "sub_1"); code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}

	g := f.ledger.grant("sub_1")
	if f.stripe.refunded["pi_1"] != 332 || g.Status != entitlements.StatusRevoked {
		t.Errorf("refunded = %d, grant = %s", f.stripe.refunded["pi_1"], g.Status)
	}
}

func TestAppleActivated_CountsRefundsAlreadyMade(t *testing.T) {
	t.Parallel()
	f := overlapping(t)
	f.addGrant(entitlements.SourceApple, "apple_1", func(*entitlements.Grant) {})
	f.stripe.refunded = map[string]int64{"pi_1": 499}
	f.stripe.refundKeys = map[string]int64{}

	f.svc.AppleActivated(context.Background(), userID)

	if got := f.stripe.did("refund"); len(got) != 0 {
		t.Errorf("refunds = %v", got)
	}
}

func TestWebhook_LifetimePurchaseSupersedesTheSubscription(t *testing.T) {
	t.Parallel()
	f := overlapping(t)
	f.stripe.session = CheckoutSession{
		ID: "cs_1", Mode: "payment", PaymentStatus: "paid", UserID: userID, Plan: PlanProLifetime,
		PaymentIntentID: "pi_life", CardCountry: "GB", Created: testNow,
	}

	if code := f.deliver(t, "evt_1", eventCheckoutCompleted, "cs_1"); code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}

	if got := f.stripe.did("refund"); !slices.Equal(got, []string{"refund pi_1 332"}) {
		t.Errorf("refunds = %v", got)
	}
	g := f.ledger.grant("sub_1")
	if g.Status != entitlements.StatusRevoked || g.RevokeReason != entitlements.RevokeRevoke {
		t.Errorf("grant = %s %s", g.Status, g.RevokeReason)
	}
	if got := f.detail("overlap_refund"); got != `{"reason":"superseded_by_lifetime","refundPence":332}` {
		t.Errorf("detail = %s", got)
	}
}

func TestReconcile_AppliesDueGrantsAndPendingOverlaps(t *testing.T) {
	t.Parallel()
	f := overlapping(t)
	due := testNow.Add(time.Hour)
	f.stripe.subs["sub_due"] = sub("sub_due", testPrices.ProMonthly, "canceled")
	f.addGrant(entitlements.SourceStripe, "sub_due", func(g *entitlements.Grant) { g.PeriodEnd = &due })
	f.addGrant(entitlements.SourceStripe, "sub_broken", func(g *entitlements.Grant) { g.PeriodEnd = &due })
	f.stripe.subs["sub_broken"] = sub("sub_broken", "price_unknown", "active")
	f.stripe.failOn = map[string]error{"subscription sub_broken": errors.New("stripe down")}
	f.addGrant(entitlements.SourceApple, "apple_1", func(*entitlements.Grant) {})

	checked, failed, err := f.svc.Reconcile(context.Background())

	if err == nil || failed != 2 || checked != 3 {
		t.Errorf("checked = %d, failed = %d, err = %v", checked, failed, err)
	}
	if f.ledger.grant("sub_due").Status != entitlements.StatusExpired {
		t.Errorf("due grant = %s", f.ledger.grant("sub_due").Status)
	}
	if f.ledger.grant("sub_1").Status != entitlements.StatusRevoked {
		t.Errorf("overlapping grant = %s", f.ledger.grant("sub_1").Status)
	}
	if !slices.ContainsFunc(f.ledger.events, func(e entitlements.Event) bool {
		return e.Source == entitlements.EventSourceReconcile
	}) {
		t.Error("no event with source reconcile")
	}
}
