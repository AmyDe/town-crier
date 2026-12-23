//go:build integration

package entitlements

import (
	"context"
	"testing"
	"time"
)

func TestService_ActiveSubscription(t *testing.T) {
	f := newServiceFixture(t)
	ctx := context.Background()
	stripeEnd := intNow.Add(-time.Hour)
	lifetimePurchase := intNow.Add(-24 * time.Hour)

	tests := []struct {
		name      string
		grants    []Grant
		source    string
		autoRenew bool
		periodEnd *time.Time
	}{
		{name: "no grants"},
		{
			name: "stripe period end excludes the access leeway",
			grants: []Grant{{Source: SourceStripe, ExternalID: "sub_1", Tier: TierPro, BillingInterval: IntervalMonth,
				Status: StatusActive, PeriodEnd: &stripeEnd, AutoRenew: true}},
			source: "stripe", autoRenew: true, periodEnd: &stripeEnd,
		},
		{
			name: "lifetime wins and has no period end",
			grants: []Grant{
				{Source: SourceApple, ExternalID: "otid", Tier: TierPro, BillingInterval: IntervalMonth,
					Status: StatusActive, PeriodEnd: &intEnd, AutoRenew: true},
				{Source: SourceStripeLifetime, ExternalID: "pi_1", Tier: TierPro, BillingInterval: IntervalLifetime,
					Status: StatusActive, PurchasedAt: &lifetimePurchase},
			},
			source: "stripe_lifetime",
		},
		{
			name: "grace without a period end reports the grace end",
			grants: []Grant{{Source: SourceOfferCode, ExternalID: "code", Tier: TierPro,
				Status: StatusGrace, GraceUntil: &intEnd}},
			source: "offer_code", periodEnd: &intEnd,
		},
		{
			name: "expired grant",
			grants: []Grant{{Source: SourceApple, ExternalID: "old", Tier: TierPro, BillingInterval: IntervalMonth,
				Status: StatusExpired, PeriodEnd: &intEnd}},
		},
	}
	for i, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			userID := "reader-" + string(rune('a'+i))
			for _, g := range tc.grants {
				g.UserID, g.LastEventAt = userID, intNow
				g.ExternalID += userID
				if _, err := f.store.Upsert(ctx, f.pool, g); err != nil {
					t.Fatalf("Upsert: %v", err)
				}
			}

			source, autoRenew, periodEnd, err := f.svc.ActiveSubscription(ctx, userID)

			if err != nil {
				t.Fatalf("ActiveSubscription: %v", err)
			}
			if source != tc.source || autoRenew != tc.autoRenew {
				t.Errorf("source = %q, autoRenew = %v, want %q and %v", source, autoRenew, tc.source, tc.autoRenew)
			}
			if (periodEnd == nil) != (tc.periodEnd == nil) || (periodEnd != nil && !periodEnd.Equal(*tc.periodEnd)) {
				t.Errorf("periodEnd = %v, want %v", periodEnd, tc.periodEnd)
			}
		})
	}
}
