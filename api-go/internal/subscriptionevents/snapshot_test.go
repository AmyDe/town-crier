package subscriptionevents

import (
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

func strp(s string) *string { return &s }

func TestSnapshotOf_PlanRule(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		p    profiles.UserProfile
		want Snapshot
	}{
		{"free", profiles.UserProfile{Tier: profiles.TierFree}, Snapshot{Tier: profiles.TierFree, Plan: PlanNone}},
		{"lifetime wins over active subscription", profiles.UserProfile{
			Tier: profiles.TierPro, LifetimeTier: profiles.TierPro, LifetimeOriginalTransactionID: strp("l"),
			SubscriptionProductID: strp(productProAnnual),
		}, Snapshot{Tier: profiles.TierPro, Plan: PlanLifetime}},
		{"annual", profiles.UserProfile{Tier: profiles.TierPro, SubscriptionProductID: strp(productProAnnual)},
			Snapshot{Tier: profiles.TierPro, Plan: PlanAnnual}},
		{"monthly", profiles.UserProfile{Tier: profiles.TierPersonal, SubscriptionProductID: strp("uk.towncrierapp.personal.monthly")},
			Snapshot{Tier: profiles.TierPersonal, Plan: PlanMonthly}},
		{"offer code grant after app store sub (product cleared)", profiles.UserProfile{Tier: profiles.TierPro, OriginalTransactionID: strp("o")},
			Snapshot{Tier: profiles.TierPro, Plan: PlanComped}},
		{"trial", profiles.UserProfile{Tier: profiles.TierPro, SubscriptionProductID: strp(productProAnnual), SubscriptionInTrial: true},
			Snapshot{Tier: profiles.TierPro, Plan: PlanAnnual, InTrial: true}},
		{"lifetime ignores trial flag", profiles.UserProfile{
			Tier: profiles.TierPro, LifetimeTier: profiles.TierPro, LifetimeOriginalTransactionID: strp("l"), SubscriptionInTrial: true,
		}, Snapshot{Tier: profiles.TierPro, Plan: PlanLifetime}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := SnapshotOf(&tc.p); got != tc.want {
				t.Errorf("SnapshotOf = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestSnapshotOf_Cancelled(t *testing.T) {
	t.Parallel()
	on, off := true, false
	monthly := profiles.UserProfile{Tier: profiles.TierPro, SubscriptionProductID: strp("uk.towncrierapp.pro.monthly")}
	annual := profiles.UserProfile{Tier: profiles.TierPro, SubscriptionProductID: strp(productProAnnual)}
	lifetime := profiles.UserProfile{
		Tier: profiles.TierPro, LifetimeTier: profiles.TierPro, LifetimeOriginalTransactionID: strp("l"),
		SubscriptionProductID: strp(productProAnnual),
	}
	tests := []struct {
		name      string
		p         profiles.UserProfile
		autoRenew *bool
		want      bool
	}{
		{"monthly off", monthly, &off, true},
		{"annual off", annual, &off, true},
		{"monthly on", monthly, &on, false},
		{"monthly unknown", monthly, nil, false},
		{"lifetime", lifetime, &off, false},
		{"comped", profiles.UserProfile{Tier: profiles.TierPro}, &off, false},
		{"none", profiles.UserProfile{Tier: profiles.TierFree}, &off, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p := tc.p
			p.SubscriptionAutoRenew = tc.autoRenew
			if got := SnapshotOf(&p).Cancelled; got != tc.want {
				t.Errorf("Cancelled = %v, want %v", got, tc.want)
			}
		})
	}
}

// Unknown status is not cancelled, so only a first "off" is news.
func TestClassify_FromUnknownAutoRenew(t *testing.T) {
	t.Parallel()
	on, off := true, false
	p := profiles.UserProfile{Tier: profiles.TierPro, SubscriptionProductID: strp(productProAnnual)}
	before := SnapshotOf(&p)
	for name, tc := range map[string]struct {
		autoRenew *bool
		want      EventType
	}{
		"to on":  {&on, ""},
		"to off": {&off, EventRenewalCancelled},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			after := p
			after.SubscriptionAutoRenew = tc.autoRenew
			if got, _ := Classify(before, SnapshotOf(&after)); got != tc.want {
				t.Errorf("Classify = %q, want %q", got, tc.want)
			}
		})
	}
}
