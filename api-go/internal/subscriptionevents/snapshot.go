package subscriptionevents

import "github.com/AmyDe/town-crier/api-go/internal/profiles"

// productProAnnual mirrors subscriptions.ProductProAnnual and
// stripeProAnnual mirrors billing.PlanProAnnual; this package cannot import
// either because both depend on it. Their tests pin the pairs together.
// playProAnnual is the ledger product id of a Google Play annual plan.
const (
	productProAnnual = "uk.towncrierapp.pro.annual"
	stripeProAnnual  = "pro_annual"
	playProAnnual    = "play_pro_annual"
)

// Plan is the billing arrangement behind a paid tier.
type Plan string

// Plan values as they appear on the wire.
const (
	PlanNone     Plan = "none"
	PlanMonthly  Plan = "monthly"
	PlanAnnual   Plan = "annual"
	PlanLifetime Plan = "lifetime"
	PlanComped   Plan = "comped"
)

// Snapshot is the stored subscription state of a profile at one moment.
type Snapshot struct {
	Tier    profiles.SubscriptionTier
	Plan    Plan
	InTrial bool
	// Cancelled is true for a monthly or annual plan whose auto-renew is known
	// to be off. Unknown status is not cancelled.
	Cancelled bool
}

// SnapshotOf reads the profile's stored (not effective) subscription state. The
// sweep only sees profiles whose effective tier has already lapsed, so an
// effective-tier snapshot would hide every sweep downgrade.
func SnapshotOf(p *profiles.UserProfile) Snapshot {
	plan := planOf(p)
	recurring := plan == PlanMonthly || plan == PlanAnnual
	return Snapshot{
		Tier:      p.Tier,
		Plan:      plan,
		InTrial:   recurring && p.SubscriptionInTrial,
		Cancelled: recurring && p.SubscriptionAutoRenew != nil && !*p.SubscriptionAutoRenew,
	}
}

func planOf(p *profiles.UserProfile) Plan {
	switch {
	case p.LifetimeTier.IsPaid():
		return PlanLifetime
	case p.Tier == profiles.TierFree:
		return PlanNone
	case p.SubscriptionProductID != nil && isAnnual(*p.SubscriptionProductID):
		return PlanAnnual
	case p.SubscriptionProductID != nil:
		return PlanMonthly
	default:
		return PlanComped
	}
}

func isAnnual(productID string) bool {
	return productID == productProAnnual || productID == stripeProAnnual || productID == playProAnnual
}
