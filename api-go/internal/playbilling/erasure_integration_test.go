//go:build integration

package playbilling

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/erasure"
)

// noData stands in for the erasure steps that hold nothing here.
type noData struct{}

func (noData) DeleteAllByUserID(context.Context, string) error            { return nil }
func (noData) AnonymiseRedemptionsByUserID(context.Context, string) error { return nil }
func (noData) DeleteUser(context.Context, string) error                   { return nil }

func (f *flow) erase() error {
	return erasure.Cascade(context.Background(), userID, erasure.Deleters{
		Notifications: noData{}, WatchZones: noData{}, SavedApplications: noData{}, DeviceRegistrations: noData{},
		NotificationState: noData{}, Webhooks: noData{}, OfferCodes: noData{}, Auth0: noData{},
		Billing:            NewEraser(f.play, f.ledger),
		SubscriptionLedger: entitlements.NewEraser(f.pool),
		Profile:            f.store,
	})
}

func TestIntegration_ErasureStopsBillingThenRemovesTheRows(t *testing.T) {
	const cancelTok = "cancel tok DEVELOPER_REQUESTED_STOP_PAYMENTS"
	f := newPushFlow(t)
	f.play.subs["tok"] = f.sub(userID, ProductPro)
	if _, err := f.svc.ApplySubscription(context.Background(), "tok", verifyOrigin, userID); err != nil {
		t.Fatal(err)
	}
	rows := func() int {
		return f.count(t, "SELECT count(*) FROM users WHERE user_id = $1", userID) +
			f.count(t, "SELECT count(*) FROM subscription_grants WHERE user_id = $1", userID)
	}

	f.play.failOn[cancelTok] = ErrUnavailable
	if err := f.erase(); err == nil {
		t.Fatal("want the failed cancel")
	}
	if got := rows(); got != 2 {
		t.Fatalf("%d rows after a failed cancel, want the account and its grant", got)
	}

	delete(f.play.failOn, cancelTok)
	if err := f.erase(); err != nil {
		t.Fatal(err)
	}
	if got := rows(); got != 0 || len(f.play.did(cancelTok)) != 2 {
		t.Fatalf("%d rows, calls %v", got, f.play.calls)
	}

	s := f.play.subs["tok"]
	s.AckPending = true
	f.play.subs["tok"] = s
	acks := len(f.play.did("ack"))

	code := f.push("late", `{"packageName":"`+testPackage+`","subscriptionNotification":{"notificationType":3,"purchaseToken":"tok"}}`)

	if code != http.StatusNoContent {
		t.Fatalf("late notification = %d", code)
	}
	if n := f.count(t, "SELECT count(*) FROM subscription_events WHERE external_event_id = 'late' AND outcome = 'no_user' AND user_id IS NULL"); n != 1 {
		t.Errorf("late message recorded %d times as no_user", n)
	}
	if len(f.play.did("ack")) != acks || rows() != 0 {
		t.Errorf("late notification acknowledged or wrote: %v", f.play.calls)
	}
}

func TestIntegration_ReconcileThroughTheLedger(t *testing.T) {
	f := newFlow(t)
	ctx := context.Background()
	f.play.subs["tok"] = f.sub(userID, ProductPro)
	f.play.products["life"] = boughtLifetime()
	life := f.play.products["life"]
	life.AccountID = f.accountID(otherID)
	f.play.products["life"] = life
	for token, apply := range map[string]applyFunc{"tok": f.svc.ApplySubscription, "life": f.svc.ApplyLifetime} {
		if _, err := apply(ctx, token, verifyOrigin, ""); err != nil {
			t.Fatal(err)
		}
	}
	f.play.voided = map[string]VoidedPage{"": {Purchases: []VoidedPurchase{{Token: "life", Reason: 1}}}}
	f.advance(time.Hour)

	if _, failed, _, err := f.svc.Reconcile(ctx); err != nil || failed != 0 {
		t.Fatalf("failed %d, %v", failed, err)
	}
	if status, reason, _ := f.grant(t, entitlements.SourceGoogleLifetime, "life"); status != "revoked" || reason != "refund" {
		t.Errorf("lifetime = %s %s", status, reason)
	}
	if f.tier(t, otherID) != "Free" || f.tier(t, userID) != "Pro" {
		t.Errorf("tiers = %s %s", f.tier(t, userID), f.tier(t, otherID))
	}

	f.play.voided = map[string]VoidedPage{"": {Purchases: []VoidedPurchase{{Token: "life", Reason: 7}}}}
	for range 2 {
		if _, _, _, err := f.svc.Reconcile(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if _, reason, _ := f.grant(t, entitlements.SourceGoogleLifetime, "life"); reason != "dispute" {
		t.Errorf("reason = %s", reason)
	}

	// Three months on, Google has forgotten the token.
	f.advance(90 * 24 * time.Hour)
	delete(f.play.subs, "tok")
	f.play.voided = nil
	if _, failed, _, err := f.svc.Reconcile(ctx); err != nil || failed != 0 {
		t.Fatalf("forgotten token: failed %d, %v", failed, err)
	}
	if status, _, autoRenew := f.grant(t, entitlements.SourceGoogle, "tok"); status != "expired" || autoRenew {
		t.Errorf("forgotten grant = %s, renews %v", status, autoRenew)
	}
	due, err := f.ledger.GoogleDueForReconcile(ctx, 48*time.Hour)
	if err != nil || len(due) != 0 {
		t.Errorf("still due: %v, %v", due, err)
	}
}
