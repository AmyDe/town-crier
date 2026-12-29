package subscriptionevents

import (
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

func TestGooglePlayValuesAsTheyAppearOnTheWire(t *testing.T) {
	t.Parallel()
	got := []string{string(SourceGooglePlay), string(AlertChargebackReview), string(AlertStoreOverlap), string(AlertUnacknowledgedRefund)}
	want := []string{"google_play", "chargeback_review", "store_overlap", "unacknowledged_refund"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("value %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestSnapshotOf_GooglePlayPlans(t *testing.T) {
	t.Parallel()
	for product, want := range map[string]Plan{
		"play_pro_annual":       PlanAnnual,
		"play_pro_monthly":      PlanMonthly,
		"play_personal_monthly": PlanMonthly,
	} {
		p := profiles.UserProfile{Tier: profiles.TierPro, SubscriptionProductID: &product}
		if got := SnapshotOf(&p).Plan; got != want {
			t.Errorf("%s: plan = %q, want %q", product, got, want)
		}
	}
}

func TestClassify_GooglePlayRenewalCancelledAndResumed(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	end := now.AddDate(0, 1, 0)
	snapshot := func(autoRenew bool) Snapshot {
		cache := entitlements.Project(entitlements.Cache{}, []entitlements.Grant{{
			Source: entitlements.SourceGoogle, ExternalID: "token", Tier: entitlements.TierPro,
			ProductID: "play_pro_monthly", BillingInterval: entitlements.IntervalMonth,
			Status: entitlements.StatusActive, PeriodEnd: &end, AutoRenew: autoRenew,
		}}, now)
		var p profiles.UserProfile
		p.ApplyLedger(cache)
		return SnapshotOf(&p)
	}

	if got, ok := Classify(snapshot(true), snapshot(false)); !ok || got != EventRenewalCancelled {
		t.Errorf("turning renewal off = %q %v", got, ok)
	}
	if got, ok := Classify(snapshot(false), snapshot(true)); !ok || got != EventRenewalResumed {
		t.Errorf("turning renewal on = %q %v", got, ok)
	}
}
