// Package playbilling verifies Google Play purchases against the Play Developer
// API and applies their state to the subscription ledger.
package playbilling

import "github.com/AmyDe/town-crier/api-go/internal/entitlements"

// Product ids in Play Console.
const (
	ProductPersonal = "uk.towncrierapp.personal"
	ProductPro      = "uk.towncrierapp.pro"
	ProductLifetime = "uk.towncrierapp.pro.lifetime"
)

// Ledger product ids. They differ from the Play ids because elsewhere an id
// starting "uk.towncrierapp." means Apple.
const (
	PlanPersonalMonthly = "play_personal_monthly"
	PlanProMonthly      = "play_pro_monthly"
	PlanProAnnual       = "play_pro_annual"
	PlanProLifetime     = "play_pro_lifetime"
)

type plan struct {
	key      string
	tier     entitlements.Tier
	interval entitlements.Interval
}

var lifetimePlan = plan{PlanProLifetime, entitlements.TierPro, entitlements.IntervalLifetime}

func subscriptionPlan(productID, basePlanID string) (plan, bool) {
	switch {
	case productID == ProductPersonal && basePlanID == "monthly":
		return plan{PlanPersonalMonthly, entitlements.TierPersonal, entitlements.IntervalMonth}, true
	case productID == ProductPro && basePlanID == "monthly":
		return plan{PlanProMonthly, entitlements.TierPro, entitlements.IntervalMonth}, true
	case productID == ProductPro && basePlanID == "annual":
		return plan{PlanProAnnual, entitlements.TierPro, entitlements.IntervalYear}, true
	default:
		return plan{}, false
	}
}
