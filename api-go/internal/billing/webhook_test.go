package billing

import (
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

func TestWebhook_RejectsABadSignature(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	rec := serve(f.mux, http.MethodPost, "/v1/webhooks/stripe", `{"id":"evt_1","type":"x"}`,
		http.Header{"Stripe-Signature": {"t=1,v1=00"}})
	if rec.Code != 400 || len(f.stripe.calls) != 0 || len(f.ledger.events) != 0 {
		t.Errorf("status = %d, calls = %v", rec.Code, f.stripe.calls)
	}
}

func TestWebhook_AppliesFetchedStateOnce(t *testing.T) {
	t.Parallel()
	for _, typ := range []string{eventSubscriptionCreated, eventSubscriptionUpdated, eventSubscriptionDeleted} {
		t.Run(typ, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.stripe.subs["sub_1"] = sub("sub_1", "price_a", "active")

			for range 2 {
				if code := f.deliver(t, "evt_1", typ, "sub_1"); code != 200 {
					t.Fatalf("status = %d", code)
				}
			}

			g := f.ledger.grant("sub_1")
			if g.Status != entitlements.StatusActive || g.Tier != entitlements.TierPro || g.ProductID != PlanProAnnual ||
				g.BillingInterval != entitlements.IntervalYear || !g.AutoRenew || g.PurchasedAt == nil || !g.LastEventAt.Equal(testNow) {
				t.Errorf("grant = %+v", g)
			}
			if got := f.stripe.did("fetch subscription"); len(got) != 1 {
				t.Errorf("fetches = %v", got)
			}
			if !slices.Equal(f.auth0.tiers, []string{"Pro"}) || !slices.Equal(f.notify.changes, []string{"paid_started annual"}) {
				t.Errorf("auth0 = %v, changes = %v", f.auth0.tiers, f.notify.changes)
			}
		})
	}
}

func TestWebhook_StatusMapping(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		change    func(*Subscription)
		status    entitlements.Status
		autoRenew bool
		inTrial   bool
	}{
		"trialing":             {func(s *Subscription) { s.Status = "trialing" }, entitlements.StatusActive, true, true},
		"active":               {func(*Subscription) {}, entitlements.StatusActive, true, false},
		"past due":             {func(s *Subscription) { s.Status = "past_due" }, entitlements.StatusGrace, true, false},
		"canceled":             {func(s *Subscription) { s.Status = "canceled" }, entitlements.StatusExpired, false, false},
		"unpaid":               {func(s *Subscription) { s.Status = "unpaid" }, entitlements.StatusExpired, false, false},
		"incomplete expired":   {func(s *Subscription) { s.Status = "incomplete_expired" }, entitlements.StatusExpired, false, false},
		"cancel at period end": {func(s *Subscription) { s.CancelAtPeriodEnd = true }, entitlements.StatusActive, false, false},
		"cancel at a date":     {func(s *Subscription) { s.CancelAt = testNow.AddDate(0, 0, 3) }, entitlements.StatusActive, false, false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			s := sub("sub_1", "price_m", "active")
			tc.change(&s)
			f.stripe.subs["sub_1"] = s

			if code := f.deliver(t, "evt_1", eventSubscriptionUpdated, "sub_1"); code != 200 {
				t.Fatalf("status = %d", code)
			}

			g := f.ledger.grant("sub_1")
			if g.Status != tc.status || g.AutoRenew != tc.autoRenew || g.InTrial != tc.inTrial || g.HadTrial != tc.inTrial {
				t.Errorf("grant = %+v", g)
			}
		})
	}
}

func TestWebhook_PastDueAccessEndsSevenDaysAfterTheUnpaidPeriodStarts(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := sub("sub_1", "price_m", "past_due")
	f.stripe.subs["sub_1"] = s
	f.deliver(t, "evt_1", eventSubscriptionUpdated, "sub_1")

	g := f.ledger.grant("sub_1")
	end := s.CurrentPeriodStart.Add(7 * 24 * time.Hour)
	if !g.GivesAccessAt(end.Add(-time.Second)) || g.GivesAccessAt(end) {
		t.Errorf("access must end at %v: %+v", end, g)
	}
	res := entitlements.Resolve([]entitlements.Grant{g}, testNow)
	if res.SubscriptionExpiry == nil || res.SubscriptionExpiry.After(end) || !res.GracePeriodExpiry.Equal(end) {
		t.Errorf("resolution = %+v", res)
	}
}

func TestWebhook_UnappliedEventsAnswer200(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		change  func(*Subscription)
		object  string
		outcome entitlements.Outcome
		alerts  []subscriptionevents.AlertKind
	}{
		"incomplete":     {func(s *Subscription) { s.Status = "incomplete" }, "sub_1", entitlements.OutcomeIgnored, nil},
		"unknown price":  {func(s *Subscription) { s.PriceID = "price_x" }, "sub_1", entitlements.OutcomeRejected, []subscriptionevents.AlertKind{"rejected"}},
		"no user id":     {func(s *Subscription) { s.UserID = "" }, "sub_1", entitlements.OutcomeNoUser, []subscriptionevents.AlertKind{"no_user"}},
		"unknown user":   {func(s *Subscription) { s.UserID = "u9" }, "sub_1", entitlements.OutcomeNoUser, []subscriptionevents.AlertKind{"no_user"}},
		"missing object": {func(*Subscription) {}, "sub_9", entitlements.OutcomeRejected, []subscriptionevents.AlertKind{"rejected"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			s := sub("sub_1", "price_m", "active")
			tc.change(&s)
			f.stripe.subs["sub_1"] = s

			if code := f.deliver(t, "evt_1", eventSubscriptionCreated, tc.object); code != 200 {
				t.Fatalf("status = %d", code)
			}

			if len(f.ledger.grants) != 0 || len(f.ledger.events) != 1 || f.ledger.events[0].Outcome != tc.outcome ||
				!slices.Equal(f.notify.alerts, tc.alerts) {
				t.Errorf("events = %+v, alerts = %v", f.ledger.events, f.notify.alerts)
			}
		})
	}
}

func TestWebhook_UnhandledTypeIsRecordedAsIgnored(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if code := f.deliver(t, "evt_1", "invoice.paid", "in_1"); code != 200 || f.ledger.events[0].Outcome != entitlements.OutcomeIgnored {
		t.Errorf("status = %d, events = %+v", code, f.ledger.events)
	}
}

func TestWebhook_TransientFailureLeavesTheEventForARetry(t *testing.T) {
	t.Parallel()
	for name, fail := range map[string]func(*fixture, error){
		"stripe": func(f *fixture, err error) { f.stripe.err = err },
		"ledger": func(f *fixture, err error) { f.ledger.err = err },
		"auth0":  func(f *fixture, err error) { f.auth0.err = err },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.stripe.subs["sub_1"] = sub("sub_1", "price_m", "active")
			fail(f, errors.New("down"))

			if code := f.deliver(t, "evt_1", eventSubscriptionUpdated, "sub_1"); code != 500 {
				t.Fatalf("status = %d", code)
			}
			fail(f, nil)
			f.auth0.tiers = nil
			if code := f.deliver(t, "evt_1", eventSubscriptionUpdated, "sub_1"); code != 200 {
				t.Fatalf("retry = %d", code)
			}

			if !slices.Equal(f.auth0.tiers, []string{"Pro"}) {
				t.Errorf("the retry must sync Auth0: %v", f.auth0.tiers)
			}
		})
	}
}

func checkoutSession(mode, plan, country string) CheckoutSession {
	s := CheckoutSession{ID: "cs_1", Mode: mode, PaymentStatus: "paid", UserID: userID, Plan: plan,
		CustomerID: "cus_1", CardCountry: country, Created: testNow.Add(-time.Minute)}
	if mode == modePayment {
		s.PaymentIntentID = "pi_life"
	} else {
		s.SubscriptionID = "sub_1"
	}
	return s
}

func (f *fixture) lastOutcome(t *testing.T) string {
	t.Helper()
	rec := serve(f.mux, http.MethodGet, "/v1/billing/status", "", nil)
	return rec.Body.String()
}

func startCheckout(f *fixture) {
	f.ledger.events = append(f.ledger.events, entitlements.Event{Source: entitlements.EventSourceCheckout,
		EventType: checkoutCreated, GrantExternalID: "cs_1", OccurredAt: testNow.Add(-time.Minute)})
}

func TestWebhook_CheckoutCompleted(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		session CheckoutSession
		key     string
		source  entitlements.Source
		trial   string
	}{
		"subscription": {checkoutSession(modeSubscription, PlanProMonthly, "GB"), "sub_1", entitlements.SourceStripe, "false"},
		"lifetime":     {checkoutSession(modePayment, PlanProLifetime, "GB"), "pi_life", entitlements.SourceStripeLifetime, "true"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			startCheckout(f)
			f.stripe.session = tc.session
			f.stripe.subs["sub_1"] = sub("sub_1", "price_m", "trialing")

			if code := f.deliver(t, "evt_1", eventCheckoutCompleted, "cs_1"); code != 200 {
				t.Fatalf("status = %d", code)
			}

			g := f.ledger.grant(tc.key)
			if g.Source != tc.source || g.Status != entitlements.StatusActive || g.Tier != entitlements.TierPro || g.PurchasedAt == nil {
				t.Errorf("grant = %+v", g)
			}
			if got := f.lastOutcome(t); got != `{"available":true,"lastCheckoutOutcome":"active","trialAvailable":`+tc.trial+`}` {
				t.Errorf("outcome = %s", got)
			}
			if len(f.stripe.did("refund")) != 0 || len(f.stripe.did("cancel")) != 0 {
				t.Errorf("calls = %v", f.stripe.calls)
			}
		})
	}
}

func TestWebhook_UnpaidLifetimeGrantsNothing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.stripe.session = checkoutSession(modePayment, PlanProLifetime, "GB")
	f.stripe.session.PaymentStatus = "unpaid"

	if code := f.deliver(t, "evt_1", eventCheckoutCompleted, "cs_1"); code != 200 || len(f.ledger.grants) != 0 {
		t.Errorf("status = %d, grants = %+v", code, f.ledger.grants)
	}
}

func TestWebhook_NonUKCardIsRefundedAndStaysRevoked(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		session CheckoutSession
		key     string
		calls   []string
	}{
		"subscription": {checkoutSession(modeSubscription, PlanProMonthly, "FR"), "sub_1", []string{"refund pi_1 0", "cancel sub_1"}},
		"no country":   {checkoutSession(modeSubscription, PlanProMonthly, ""), "sub_1", []string{"refund pi_1 0", "cancel sub_1"}},
		"lifetime":     {checkoutSession(modePayment, PlanProLifetime, "US"), "pi_life", []string{"refund pi_life 0"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			startCheckout(f)
			f.stripe.session = tc.session
			f.stripe.subs["sub_1"] = sub("sub_1", "price_m", "active")
			f.stripe.payments["in_sub_1"] = []string{"pi_1"}

			if code := f.deliver(t, "evt_1", eventCheckoutCompleted, "cs_1"); code != 200 {
				t.Fatalf("status = %d", code)
			}
			if code := f.deliver(t, "evt_2", eventSubscriptionUpdated, "sub_1"); code != 200 {
				t.Fatalf("later event = %d", code)
			}

			var money []string
			for _, c := range f.stripe.calls {
				if c[0] == 'r' || c[0] == 'c' && c[1] == 'a' {
					money = append(money, c)
				}
			}
			if !slices.Equal(money, tc.calls) {
				t.Errorf("calls = %v, want %v", money, tc.calls)
			}
			g := f.ledger.grant(tc.key)
			if g.Status != entitlements.StatusRevoked || g.RevokeReason != entitlements.RevokeNonUKCard {
				t.Errorf("grant = %+v", g)
			}
			if got := f.lastOutcome(t); got != `{"available":true,"lastCheckoutOutcome":"rejected_non_uk_card","trialAvailable":true}` {
				t.Errorf("outcome = %s", got)
			}
			if !slices.Contains(f.notify.alerts, subscriptionevents.AlertNonUKRefund) || f.auth0.tiers[0] != "Free" {
				t.Errorf("alerts = %v, auth0 = %v", f.notify.alerts, f.auth0.tiers)
			}
		})
	}
}

func TestWebhook_Dispute(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	customer := "cus_1"
	f.users.profile.StripeCustomerID, f.stripe.disputeCustomer = &customer, customer
	f.stripe.subs["sub_1"] = sub("sub_1", "price_m", "active")
	offer := paidGrant(entitlements.SourceOfferCode, false)
	offer.ExternalID, offer.ID = "offer", 2
	life := paidGrant(entitlements.SourceStripeLifetime, false)
	life.ExternalID, life.ID = "pi_life", 3
	stripeSub := paidGrant(entitlements.SourceStripe, true)
	stripeSub.ExternalID = "sub_1"
	f.ledger.grants = []entitlements.Grant{stripeSub, offer, life}

	if code := f.deliver(t, "evt_1", eventDisputeCreated, "dp_1"); code != 200 {
		t.Fatalf("status = %d", code)
	}

	for _, key := range []string{"sub_1", "pi_life"} {
		if g := f.ledger.grant(key); g.Status != entitlements.StatusRevoked || g.RevokeReason != entitlements.RevokeDispute {
			t.Errorf("%s = %+v", key, g)
		}
	}
	if g := f.ledger.grant("offer"); g.Status != entitlements.StatusActive {
		t.Errorf("offer code = %+v", g)
	}
	if len(f.stripe.did("cancel sub_1")) != 1 || len(f.stripe.did("refund")) != 0 ||
		!slices.Equal(f.notify.alerts, []subscriptionevents.AlertKind{"dispute"}) {
		t.Errorf("calls = %v, alerts = %v", f.stripe.calls, f.notify.alerts)
	}
}

func lifetimeGrantFor(paymentIntentID string, id int64) entitlements.Grant {
	g := paidGrant(entitlements.SourceStripeLifetime, false)
	g.ExternalID, g.ID = paymentIntentID, id
	return g
}

func refundFixture(t *testing.T, charge fakeCharge, grants ...entitlements.Grant) *fixture {
	t.Helper()
	f := newFixture(t)
	f.stripe.charges = map[string]fakeCharge{"ch_1": charge}
	f.ledger.grants = grants
	f.ledger.cache = entitlements.Project(f.ledger.cache, grants, testNow)
	f.users.profile.ApplyLedger(f.ledger.cache)
	return f
}

func (f *fixture) lastEvent() entitlements.Event { return f.ledger.events[len(f.ledger.events)-1] }

func TestWebhook_FullRefundRevokesLifetime(t *testing.T) {
	t.Parallel()
	f := refundFixture(t, fakeCharge{"pi_life", true}, lifetimeGrantFor("pi_life", 1))

	for range 2 {
		if code := f.deliver(t, "evt_1", eventChargeRefunded, "ch_1"); code != 200 {
			t.Fatalf("status = %d", code)
		}
	}

	g := f.ledger.grant("pi_life")
	if g.Status != entitlements.StatusRevoked || g.RevokeReason != entitlements.RevokeRefund {
		t.Errorf("grant = %+v", g)
	}
	if !slices.Equal(f.auth0.tiers, []string{"Free"}) || len(f.notify.changes) != 1 || len(f.notify.alerts) != 0 {
		t.Errorf("auth0 = %v, changes = %v, alerts = %v", f.auth0.tiers, f.notify.changes, f.notify.alerts)
	}
	if got := f.stripe.did("fetch charge"); len(got) != 1 || f.lastEvent().Outcome != entitlements.OutcomeApplied {
		t.Errorf("fetches = %v, event = %+v", got, f.lastEvent())
	}
}

func TestWebhook_FullRefundKeepsAccessPaidForAnotherWay(t *testing.T) {
	t.Parallel()
	apple := paidGrant(entitlements.SourceApple, true)
	apple.ExternalID, apple.ID = "otid", 2
	f := refundFixture(t, fakeCharge{"pi_life", true}, lifetimeGrantFor("pi_life", 1), apple)

	if code := f.deliver(t, "evt_1", eventChargeRefunded, "ch_1"); code != 200 {
		t.Fatalf("status = %d", code)
	}

	if f.ledger.grant("pi_life").Status != entitlements.StatusRevoked || f.ledger.grant("otid").Status != entitlements.StatusActive ||
		!slices.Equal(f.auth0.tiers, []string{"Personal"}) {
		t.Errorf("grants = %+v, auth0 = %v", f.ledger.grants, f.auth0.tiers)
	}
}

func TestWebhook_RefundsThatChangeNoGrant(t *testing.T) {
	t.Parallel()
	for name, charge := range map[string]fakeCharge{
		"partial refund":      {"pi_life", false},
		"no payment intent":   {"", true},
		"no grant":            {"pi_other", true},
		"subscription charge": {"pi_sub", true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			stripeSub := paidGrant(entitlements.SourceStripe, true)
			stripeSub.ExternalID, stripeSub.ID = "sub_1", 2
			f := refundFixture(t, charge, lifetimeGrantFor("pi_life", 1), stripeSub)

			if code := f.deliver(t, "evt_1", eventChargeRefunded, "ch_1"); code != 200 {
				t.Fatalf("status = %d", code)
			}

			if f.ledger.grant("pi_life").Status != entitlements.StatusActive || f.ledger.grant("sub_1").Status != entitlements.StatusActive {
				t.Errorf("grants = %+v", f.ledger.grants)
			}
			if f.lastEvent().Outcome != entitlements.OutcomeIgnored || len(f.notify.alerts) != 0 || len(f.notify.changes) != 0 {
				t.Errorf("event = %+v, alerts = %v", f.lastEvent(), f.notify.alerts)
			}
		})
	}
}

func TestWebhook_RefundOfARevokedGrantKeepsItsReason(t *testing.T) {
	t.Parallel()
	revoked := lifetimeGrantFor("pi_life", 1)
	revoked.Status, revoked.RevokeReason = entitlements.StatusRevoked, entitlements.RevokeNonUKCard
	f := refundFixture(t, fakeCharge{"pi_life", true}, revoked)

	if code := f.deliver(t, "evt_1", eventChargeRefunded, "ch_1"); code != 200 {
		t.Fatalf("status = %d", code)
	}

	if g := f.ledger.grant("pi_life"); g.RevokeReason != entitlements.RevokeNonUKCard {
		t.Errorf("grant = %+v", g)
	}
	if f.lastEvent().Outcome != entitlements.OutcomeIgnored || len(f.notify.changes) != 0 {
		t.Errorf("event = %+v, changes = %v", f.lastEvent(), f.notify.changes)
	}
}

func TestWebhook_RetriedRefundStillSyncsAuth0(t *testing.T) {
	t.Parallel()
	f := refundFixture(t, fakeCharge{"pi_life", true}, lifetimeGrantFor("pi_life", 1))
	f.auth0.err = errors.New("down")
	if code := f.deliver(t, "evt_1", eventChargeRefunded, "ch_1"); code != 500 {
		t.Fatalf("status = %d", code)
	}
	f.auth0.err, f.auth0.tiers = nil, nil

	if code := f.deliver(t, "evt_1", eventChargeRefunded, "ch_1"); code != 200 {
		t.Fatalf("retry = %d", code)
	}

	if !slices.Equal(f.auth0.tiers, []string{"Free"}) {
		t.Errorf("auth0 = %v", f.auth0.tiers)
	}
}

func TestWebhook_RefundOfAMissingChargeIsRejected(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	if code := f.deliver(t, "evt_1", eventChargeRefunded, "ch_gone"); code != 200 {
		t.Fatalf("status = %d", code)
	}

	if f.lastEvent().Outcome != entitlements.OutcomeRejected || !slices.Equal(f.notify.alerts, []subscriptionevents.AlertKind{"rejected"}) {
		t.Errorf("event = %+v, alerts = %v", f.lastEvent(), f.notify.alerts)
	}
}

func TestWebhook_DuplicateLifetimeRefundEventInEitherOrder(t *testing.T) {
	t.Parallel()
	checkout := func(t *testing.T, f *fixture) {
		t.Helper()
		if code := f.deliver(t, "evt_checkout", eventCheckoutCompleted, "cs_1"); code != 200 {
			t.Fatalf("checkout = %d", code)
		}
	}
	refund := func(t *testing.T, f *fixture) {
		t.Helper()
		if code := f.deliver(t, "evt_refund", eventChargeRefunded, "ch_1"); code != 200 {
			t.Fatalf("refund = %d", code)
		}
	}
	for name, tc := range map[string]struct {
		grants []entitlements.Grant
		order  []func(*testing.T, *fixture)
	}{
		"after our revoke": {
			[]entitlements.Grant{lifetimeGrantFor("pi_first", 1)},
			[]func(*testing.T, *fixture){checkout, refund},
		},
		// Our refund was made, but the revoke had not yet committed.
		"before our revoke": {
			[]entitlements.Grant{lifetimeGrantFor("pi_first", 1), lifetimeGrantFor("pi_life", 2)},
			[]func(*testing.T, *fixture){refund, checkout},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := refundFixture(t, fakeCharge{"pi_life", true}, tc.grants...)
			f.stripe.session = checkoutSession(modePayment, PlanProLifetime, "GB")

			for _, step := range tc.order {
				step(t, f)
			}

			g := f.ledger.grant("pi_life")
			if g.Status != entitlements.StatusRevoked || g.RevokeReason != entitlements.RevokeRefund ||
				f.ledger.grant("pi_first").Status != entitlements.StatusActive {
				t.Errorf("grants = %+v", f.ledger.grants)
			}
		})
	}
}

func TestWebhook_SecondRenewingSubscriptionIsRefunded(t *testing.T) {
	t.Parallel()
	first, second := sub("sub_1", "price_m", "active"), sub("sub_2", "price_a", "active")
	first.Created = second.Created.Add(-time.Hour)
	for name, order := range map[string][]string{"in order": {"sub_1", "sub_2"}, "reversed": {"sub_2", "sub_1"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.stripe.subs["sub_1"], f.stripe.subs["sub_2"] = first, second
			f.stripe.payments["in_sub_1"], f.stripe.payments["in_sub_2"] = []string{"pi_1"}, []string{"pi_2"}

			for i, id := range order {
				if code := f.deliver(t, "evt_"+string(rune('a'+i)), eventSubscriptionCreated, id); code != 200 {
					t.Fatalf("status = %d", code)
				}
			}

			if !slices.Equal(f.stripe.did("refund"), []string{"refund pi_2 0"}) || !slices.Equal(f.stripe.did("cancel"), []string{"cancel sub_2"}) {
				t.Errorf("calls = %v", f.stripe.calls)
			}
			if f.ledger.grant("sub_1").Status != entitlements.StatusActive || f.ledger.grant("sub_2").Status != entitlements.StatusRevoked {
				t.Errorf("grants = %+v", f.ledger.grants)
			}
		})
	}
}

func TestWebhook_APlanBoughtAfterCancellingIsNotADuplicate(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	old, bought := sub("sub_1", "price_p", "active"), sub("sub_2", "price_a", "active")
	old.CancelAtPeriodEnd, old.Created = true, bought.Created.Add(-time.Hour)
	f.stripe.subs["sub_1"], f.stripe.subs["sub_2"] = old, bought

	f.deliver(t, "evt_1", eventSubscriptionCreated, "sub_2")

	if len(f.stripe.did("cancel")) != 0 || f.ledger.grant("sub_2").Status != entitlements.StatusActive {
		t.Errorf("calls = %v", f.stripe.calls)
	}
}

func TestWebhook_SecondLifetimeIsRefunded(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	first := paidGrant(entitlements.SourceStripeLifetime, false)
	first.ExternalID = "pi_first"
	f.ledger.grants = []entitlements.Grant{first}
	f.stripe.session = checkoutSession(modePayment, PlanProLifetime, "GB")

	if code := f.deliver(t, "evt_1", eventCheckoutCompleted, "cs_1"); code != 200 {
		t.Fatalf("status = %d", code)
	}

	if !slices.Equal(f.stripe.did("refund"), []string{"refund pi_life 0"}) || f.ledger.grant("pi_life").Status != entitlements.StatusRevoked ||
		f.ledger.grant("pi_first").Status != entitlements.StatusActive {
		t.Errorf("calls = %v, grants = %+v", f.stripe.calls, f.ledger.grants)
	}
}

func TestAnnualPlanKeyMatchesSubscriptionEvents(t *testing.T) {
	t.Parallel()
	product := PlanProAnnual
	p := profiles.UserProfile{Tier: profiles.TierPro, SubscriptionProductID: &product}
	if got := subscriptionevents.SnapshotOf(&p).Plan; got != subscriptionevents.PlanAnnual {
		t.Errorf("plan = %q", got)
	}
}

func TestWebhook_CancelAtPeriodEndAndUndoAreReported(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := sub("sub_1", "price_a", "active")
	for i, cancel := range []bool{false, true, true, false} {
		s.CancelAtPeriodEnd = cancel
		f.stripe.subs["sub_1"] = s
		if code := f.deliver(t, "evt_"+string(rune('a'+i)), eventSubscriptionUpdated, "sub_1"); code != 200 {
			t.Fatalf("status = %d", code)
		}
	}

	want := []string{"paid_started annual", "renewal_cancelled annual", "renewal_resumed annual"}
	if !slices.Equal(f.notify.changes, want) {
		t.Errorf("changes = %v, want %v", f.notify.changes, want)
	}
}
