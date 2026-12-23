package profiles

import (
	"testing"
	"time"
)

func TestSubscriptionView_StripeRowsWithoutALedgerReader(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 23, 12, 0, 0, 0, time.UTC)
	later := now.AddDate(0, 1, 0)
	product := "pro_monthly"
	for name, tc := range map[string]struct {
		profile UserProfile
		want    string
	}{
		"lifetime":     {UserProfile{Tier: TierPro, LifetimeTier: TierPro}, "stripe_lifetime"},
		"subscription": {UserProfile{Tier: TierPro, SubscriptionExpiry: &later, SubscriptionProductID: &product}, "stripe"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := tc.profile.subscriptionView(now).source; got != tc.want {
				t.Errorf("source = %q, want %q", got, tc.want)
			}
		})
	}
}
