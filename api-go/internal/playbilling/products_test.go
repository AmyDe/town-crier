package playbilling

import (
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

func TestSubscriptionPlan(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		product, basePlan string
		want              plan
		ok                bool
	}{
		{ProductPersonal, "monthly", plan{PlanPersonalMonthly, entitlements.TierPersonal, entitlements.IntervalMonth}, true},
		{ProductPro, "monthly", plan{PlanProMonthly, entitlements.TierPro, entitlements.IntervalMonth}, true},
		{ProductPro, "annual", plan{PlanProAnnual, entitlements.TierPro, entitlements.IntervalYear}, true},
		{ProductPersonal, "annual", plan{}, false},
		{ProductPro, "", plan{}, false},
		{ProductLifetime, "", plan{}, false},
		{"other", "monthly", plan{}, false},
	} {
		got, ok := subscriptionPlan(tc.product, tc.basePlan)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%s/%s = %+v, %v", tc.product, tc.basePlan, got, ok)
		}
	}
	if lifetimePlan != (plan{PlanProLifetime, entitlements.TierPro, entitlements.IntervalLifetime}) {
		t.Errorf("lifetime = %+v", lifetimePlan)
	}
}

func TestPlanProAnnual_IsReportedAsAnnual(t *testing.T) {
	t.Parallel()
	product := PlanProAnnual
	got := subscriptionevents.SnapshotOf(&profiles.UserProfile{Tier: profiles.TierPro, SubscriptionProductID: &product})
	if got.Plan != subscriptionevents.PlanAnnual {
		t.Errorf("plan = %s", got.Plan)
	}
}
