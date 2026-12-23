// Package billing sells web subscriptions through Stripe: checkout, the
// customer portal, checkout status and the Stripe webhook. It writes
// entitlements only through the subscription ledger.
package billing

import "github.com/AmyDe/town-crier/api-go/internal/entitlements"

// Plan keys, as sent by the web client and stored as a grant's product id.
const (
	PlanPersonalMonthly = "personal_monthly"
	PlanProMonthly      = "pro_monthly"
	PlanProAnnual       = "pro_annual"
	PlanProLifetime     = "pro_lifetime"
)

const trialDays = 7

type plan struct {
	key      string
	tier     entitlements.Tier
	interval entitlements.Interval
}

func (p plan) lifetime() bool { return p.interval == entitlements.IntervalLifetime }

var plans = map[string]plan{
	PlanPersonalMonthly: {PlanPersonalMonthly, entitlements.TierPersonal, entitlements.IntervalMonth},
	PlanProMonthly:      {PlanProMonthly, entitlements.TierPro, entitlements.IntervalMonth},
	PlanProAnnual:       {PlanProAnnual, entitlements.TierPro, entitlements.IntervalYear},
	PlanProLifetime:     {PlanProLifetime, entitlements.TierPro, entitlements.IntervalLifetime},
}

// Prices holds the Stripe price id of each plan.
type Prices struct {
	PersonalMonthly, ProMonthly, ProAnnual, ProLifetime string
}

func (p Prices) priceID(key string) string {
	switch key {
	case PlanPersonalMonthly:
		return p.PersonalMonthly
	case PlanProMonthly:
		return p.ProMonthly
	case PlanProAnnual:
		return p.ProAnnual
	case PlanProLifetime:
		return p.ProLifetime
	default:
		return ""
	}
}

func (p Prices) plan(priceID string) (plan, bool) {
	if priceID == "" {
		return plan{}, false
	}
	for key, pl := range plans {
		if p.priceID(key) == priceID {
			return pl, true
		}
	}
	return plan{}, false
}
