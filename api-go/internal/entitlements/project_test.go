package entitlements

import (
	"testing"
	"time"
)

func TestProject(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	end := now.AddDate(0, 1, 0)
	past := now.Add(-time.Hour)
	sub := Grant{Source: SourceApple, ExternalID: "o1", Tier: TierPro, ProductID: "p", BillingInterval: IntervalMonth, Status: StatusActive, PeriodEnd: &end, AutoRenew: true}
	life := Grant{Source: SourceAppleLifetime, ExternalID: "life", Tier: TierPro, BillingInterval: IntervalLifetime, Status: StatusActive, PurchasedAt: &past}

	got := Project(Cache{}, []Grant{sub, life}, now)
	if got.Tier != TierPro || got.SubscriptionExpiry == nil || !got.SubscriptionExpiry.Equal(end) || got.SubscriptionProductID != "p" {
		t.Errorf("subscription under a same-tier lifetime must stay cached: %+v", got)
	}
	if got.LifetimeTier != TierPro || got.LifetimeOriginalTransactionID != "life" || got.OriginalTransactionID != "o1" {
		t.Errorf("ids = %+v", got)
	}
	if got.SubscriptionAutoRenew == nil || !*got.SubscriptionAutoRenew {
		t.Errorf("auto renew = %v", got.SubscriptionAutoRenew)
	}

	sub.Status, sub.PeriodEnd = StatusExpired, &past
	got = Project(Cache{OriginalTransactionID: "o1"}, []Grant{sub}, now)
	if got.Tier != TierFree || got.SubscriptionExpiry != nil || got.SubscriptionProductID != "" || got.SubscriptionAutoRenew != nil {
		t.Errorf("lapsed = %+v", got)
	}
	if got.OriginalTransactionID != "o1" || got.LifetimeTier != TierFree {
		t.Errorf("lapsed ids = %+v", got)
	}
}
