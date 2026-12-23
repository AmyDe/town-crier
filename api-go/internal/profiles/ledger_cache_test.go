package profiles

import (
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
)

func TestApplyLedger_ReplacesOnlyTheSubscriptionColumns(t *testing.T) {
	t.Parallel()
	end := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	p := &UserProfile{UserID: "u1", Version: 3, SubscriptionProductID: new(string)}

	p.ApplyLedger(entitlements.Cache{
		Tier: entitlements.TierPro, LifetimeTier: entitlements.TierPersonal,
		SubscriptionExpiry: &end, OriginalTransactionID: "o1",
	})

	if p.Tier != TierPro || p.LifetimeTier != TierPersonal || p.SubscriptionExpiry != &end {
		t.Errorf("profile = %+v", p)
	}
	if p.SubscriptionProductID != nil || p.OriginalTransactionID == nil || *p.OriginalTransactionID != "o1" || p.UserID != "u1" || p.Version != 3 {
		t.Errorf("profile = %+v", p)
	}
}
