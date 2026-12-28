package subscriptionevents

import (
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

func TestClassify(t *testing.T) {
	t.Parallel()
	free := Snapshot{Tier: profiles.TierFree, Plan: PlanNone}
	proMonthly := Snapshot{Tier: profiles.TierPro, Plan: PlanMonthly}
	proTrial := Snapshot{Tier: profiles.TierPro, Plan: PlanAnnual, InTrial: true}
	proAnnual := Snapshot{Tier: profiles.TierPro, Plan: PlanAnnual}
	personal := Snapshot{Tier: profiles.TierPersonal, Plan: PlanMonthly}
	cancelledMonthly := Snapshot{Tier: profiles.TierPro, Plan: PlanMonthly, Cancelled: true}
	cancelledTrial := Snapshot{Tier: profiles.TierPro, Plan: PlanAnnual, InTrial: true, Cancelled: true}
	cancelledAnnual := Snapshot{Tier: profiles.TierPro, Plan: PlanAnnual, Cancelled: true}
	cancelledPersonal := Snapshot{Tier: profiles.TierPersonal, Plan: PlanMonthly, Cancelled: true}
	tests := []struct {
		name          string
		before, after Snapshot
		want          EventType
		wantOK        bool
	}{
		{"unchanged", proMonthly, proMonthly, "", false},
		{"free to trial", free, proTrial, EventTrialStarted, true},
		{"free to paid", free, proMonthly, EventPaidStarted, true},
		{"trial converts", proTrial, proAnnual, EventTrialConverted, true},
		{"upgrade", personal, proMonthly, EventUpgraded, true},
		{"downgrade", proMonthly, personal, EventDowngraded, true},
		{"plan change", proMonthly, proAnnual, EventPlanChanged, true},
		{"to lifetime", proMonthly, Snapshot{Tier: profiles.TierPro, Plan: PlanLifetime}, EventPlanChanged, true},
		{"revert to free", proMonthly, free, EventRevertedToFree, true},
		{"trial to free", proTrial, free, EventRevertedToFree, true},
		{"renewal or grace entry leaves snapshot unchanged", proAnnual, proAnnual, "", false},
		{"cancel paid plan", proMonthly, cancelledMonthly, EventRenewalCancelled, true},
		{"cancel trial", proTrial, cancelledTrial, EventRenewalCancelled, true},
		{"resume", cancelledMonthly, proMonthly, EventRenewalResumed, true},
		{"repeated cancel", cancelledMonthly, cancelledMonthly, "", false},
		{"upgrade outranks resume", cancelledPersonal, proMonthly, EventUpgraded, true},
		{"upgrade outranks cancel", personal, cancelledMonthly, EventUpgraded, true},
		{"trial conversion outranks cancel", proTrial, cancelledAnnual, EventTrialConverted, true},
		{"trial conversion outranks resume", cancelledTrial, proAnnual, EventTrialConverted, true},
		{"plan change outranks resume", cancelledMonthly, proAnnual, EventPlanChanged, true},
		{"plan change outranks cancel", proMonthly, cancelledAnnual, EventPlanChanged, true},
		{"cancelled then reverts", cancelledMonthly, free, EventRevertedToFree, true},
		{"new subscription already cancelled", free, cancelledMonthly, EventPaidStarted, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := Classify(tc.before, tc.after)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("Classify = (%q, %v), want (%q, %v)", got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
