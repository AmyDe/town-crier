package profiles

import "github.com/AmyDe/town-crier/api-go/internal/entitlements"

// ApplyLedger sets the subscription fields to what the ledger wrote to the
// users row, leaving every other field and Version alone.
func (p *UserProfile) ApplyLedger(c entitlements.Cache) {
	p.Tier = tierFromLedger(c.Tier)
	p.SubscriptionExpiry = c.SubscriptionExpiry
	p.GracePeriodExpiry = c.GracePeriodExpiry
	p.SubscriptionProductID = optional(c.SubscriptionProductID)
	p.SubscriptionInTrial = c.SubscriptionInTrial
	p.SubscriptionAutoRenew = c.SubscriptionAutoRenew
	p.OriginalTransactionID = optional(c.OriginalTransactionID)
	p.LifetimeTier = tierFromLedger(c.LifetimeTier)
	p.LifetimeOriginalTransactionID = optional(c.LifetimeOriginalTransactionID)
	p.LifetimePurchasedAt = c.LifetimePurchasedAt
}

func tierFromLedger(t entitlements.Tier) SubscriptionTier {
	switch t {
	case entitlements.TierPro:
		return TierPro
	case entitlements.TierPersonal:
		return TierPersonal
	default:
		return TierFree
	}
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
