//go:build integration

package billing

import (
	"context"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

func TestBillingFlow_AgainstTheRealLedger(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users", "subscription_grants", "subscription_events")
	ctx := context.Background()
	users := profiles.NewPostgresStore(pool)
	p, err := profiles.NewProfile(userID, "a@example.com", testNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := users.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.DiscardHandler)
	clock := testNow
	now := func() time.Time { return clock }
	f := newFixture(t)
	f.svc = NewService(f.stripe, entitlements.NewService(pool, logger, now), users, f.auth0, f.notify,
		f.svc.cfg, now, logger)
	f.mux = http.NewServeMux()
	Routes(f.mux, f.svc, logger)
	tier := func() string {
		t.Helper()
		got, err := users.Get(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		return got.EffectiveTier(clock).String()
	}

	if status, body, _ := f.checkout(PlanProMonthly); status != 200 {
		t.Fatalf("checkout = %d %+v", status, body)
	}
	if got := f.lastOutcome(t); got != `{"available":true,"lastCheckoutOutcome":"pending","trialAvailable":true}` {
		t.Fatalf("status = %s", got)
	}

	clock = clock.Add(time.Minute)
	f.stripe.session = checkoutSession(modeSubscription, PlanProMonthly, "GB")
	f.stripe.session.ID = "cs_" + PlanProMonthly
	f.stripe.subs["sub_1"] = sub("sub_1", "price_m", "trialing")
	for range 2 {
		if code := f.deliver(t, "evt_1", eventCheckoutCompleted, f.stripe.session.ID); code != 200 {
			t.Fatalf("completed = %d", code)
		}
	}
	if got := f.lastOutcome(t); got != `{"available":true,"lastCheckoutOutcome":"active","trialAvailable":false}` || tier() != "Pro" {
		t.Fatalf("status = %s, tier = %s", got, tier())
	}
	if status, body, _ := f.checkout(PlanProAnnual); status != 409 || body.Source != "stripe" {
		t.Fatalf("second checkout = %d %+v", status, body)
	}

	clock = clock.Add(time.Minute)
	f.stripe.disputeCustomer = "cus_new1"
	f.stripe.subs["sub_1"] = Subscription{ID: "sub_1", CustomerID: "cus_new1", UserID: userID, Status: "active",
		PriceID: "price_m", CurrentPeriodStart: testNow, CurrentPeriodEnd: testNow.AddDate(0, 1, 0)}
	if code := f.deliver(t, "evt_2", eventDisputeCreated, "dp_1"); code != 200 {
		t.Fatalf("dispute = %d", code)
	}
	clock = clock.Add(time.Minute)
	if code := f.deliver(t, "evt_3", eventSubscriptionDeleted, "sub_1"); code != 200 {
		t.Fatalf("deleted = %d", code)
	}
	var status, reason string
	if err := pool.QueryRow(ctx, `SELECT status, revoke_reason FROM subscription_grants WHERE external_id = 'sub_1'`).Scan(&status, &reason); err != nil {
		t.Fatal(err)
	}
	if status != "revoked" || reason != "dispute" || tier() != "Free" {
		t.Errorf("grant = %s %s, tier = %s", status, reason, tier())
	}
}

func TestBillingFlow_FullRefundOfALifetimeEndsAccess(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users", "subscription_grants", "subscription_events")
	ctx := context.Background()
	users := profiles.NewPostgresStore(pool)
	p, err := profiles.NewProfile(userID, "a@example.com", testNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := users.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.DiscardHandler)
	now := func() time.Time { return testNow }
	f := newFixture(t)
	f.svc = NewService(f.stripe, entitlements.NewService(pool, logger, now), users, f.auth0, f.notify,
		f.svc.cfg, now, logger)
	f.mux = http.NewServeMux()
	Routes(f.mux, f.svc, logger)
	f.stripe.session = checkoutSession(modePayment, PlanProLifetime, "GB")
	f.stripe.charges = map[string]fakeCharge{"ch_1": {"pi_life", false}}
	grant := func() (status, reason, tier string) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT status, COALESCE(revoke_reason, '') FROM subscription_grants WHERE external_id = 'pi_life'`).Scan(&status, &reason); err != nil {
			t.Fatal(err)
		}
		got, err := users.Get(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		return status, reason, got.EffectiveTier(testNow).String()
	}

	if code := f.deliver(t, "evt_1", eventCheckoutCompleted, "cs_1"); code != 200 {
		t.Fatalf("completed = %d", code)
	}
	if code := f.deliver(t, "evt_2", eventChargeRefunded, "ch_1"); code != 200 {
		t.Fatalf("partial = %d", code)
	}
	if status, _, tier := grant(); status != "active" || tier != "Pro" {
		t.Fatalf("after a partial refund: %s, %s", status, tier)
	}
	f.stripe.charges["ch_1"] = fakeCharge{"pi_life", true}
	if code := f.deliver(t, "evt_3", eventChargeRefunded, "ch_1"); code != 200 {
		t.Fatalf("full = %d", code)
	}
	if status, reason, tier := grant(); status != "revoked" || reason != "refund" || tier != "Free" {
		t.Errorf("after a full refund: %s %s, %s", status, reason, tier)
	}
}
