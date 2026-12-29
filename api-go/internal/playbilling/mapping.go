package playbilling

import (
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
)

func tierRank(t entitlements.Tier) int {
	switch t {
	case entitlements.TierPro:
		return 2
	case entitlements.TierPersonal:
		return 1
	default:
		return 0
	}
}

// entitledItem picks the line item that gives access: the latest expiry, then
// the higher tier. After a deferred downgrade the new plan has no expiry yet.
// ok is false when that item is not one of our plans.
func entitledItem(items []LineItem) (item LineItem, pl plan, ok bool) {
	for i, candidate := range items {
		candidatePlan, known := subscriptionPlan(candidate.ProductID, candidate.BasePlanID)
		better := i == 0 || candidate.ExpiryTime.After(item.ExpiryTime) ||
			(candidate.ExpiryTime.Equal(item.ExpiryTime) && tierRank(candidatePlan.tier) > tierRank(pl.tier))
		if better {
			item, pl, ok = candidate, candidatePlan, known
		}
	}
	return item, pl, ok
}

func renewing(items []LineItem) bool {
	for _, i := range items {
		// A waiting replacement renews as the other plan, so the user still pays.
		if i.AutoRenew || i.DeferredReplacement {
			return true
		}
	}
	return false
}

// subscriptionMutation maps Google's state onto a grant. A revoked grant stays
// revoked. revoked is set when Google said the purchase was taken back.
func subscriptionMutation(sub Subscription, item LineItem, pl plan, fetchedAt time.Time, revoked entitlements.RevokeReason) func(*entitlements.Grant) *entitlements.Grant {
	return func(existing *entitlements.Grant) *entitlements.Grant {
		if existing != nil && existing.Status == entitlements.StatusRevoked {
			return nil
		}
		g := &entitlements.Grant{
			Tier:            pl.tier,
			ProductID:       pl.key,
			BillingInterval: pl.interval,
			Status:          entitlements.StatusExpired,
			HadTrial:        item.FreeTrial || (existing != nil && existing.HadTrial),
			PurchasedAt:     timeOrNil(sub.StartTime),
			PeriodEnd:       timeOrNil(item.ExpiryTime),
		}
		if g.PeriodEnd == nil {
			// The ledger requires a period end, so a new purchase that ended
			// without one gets no grant.
			if existing == nil || existing.PeriodEnd == nil {
				return nil
			}
			g.PeriodEnd = existing.PeriodEnd
		}
		switch sub.State {
		case stateActive:
			g.Status, g.AutoRenew = entitlements.StatusActive, renewing(sub.Items)
		case stateGrace:
			// Google moves the expiry on during grace; the earlier period end
			// is what shows the payment is late.
			g.Status, g.AutoRenew = entitlements.StatusGrace, true
			g.GraceUntil = timeOrNil(item.ExpiryTime)
			if existing != nil && existing.PeriodEnd != nil && existing.PeriodEnd.Before(*g.PeriodEnd) {
				g.PeriodEnd = existing.PeriodEnd
			}
		case stateOnHold, statePaused:
			// Expired but still renewing: it can come back.
			g.AutoRenew = true
		case stateCanceled:
			if item.ExpiryTime.After(fetchedAt) {
				g.Status = entitlements.StatusActive
			}
		case stateExpired:
			if revoked != "" {
				g.Status, g.RevokeReason = entitlements.StatusRevoked, revoked
			}
		}
		g.InTrial = item.FreeTrial && (g.Status == entitlements.StatusActive || g.Status == entitlements.StatusGrace)
		return g
	}
}

// lifetimeMutation maps a one-time purchase onto a grant. A cancelled purchase
// revokes an existing grant and never creates one.
func lifetimeMutation(p ProductPurchase, revoked entitlements.RevokeReason) func(*entitlements.Grant) *entitlements.Grant {
	return func(existing *entitlements.Grant) *entitlements.Grant {
		if existing != nil && existing.Status == entitlements.StatusRevoked {
			return nil
		}
		if p.State == purchaseCancelled {
			if existing == nil {
				return nil
			}
			g := *existing
			g.Status, g.RevokeReason = entitlements.StatusRevoked, revoked
			if g.RevokeReason == "" {
				g.RevokeReason = entitlements.RevokeRevoke
			}
			return &g
		}
		return &entitlements.Grant{
			Tier:            lifetimePlan.tier,
			ProductID:       lifetimePlan.key,
			BillingInterval: lifetimePlan.interval,
			Status:          entitlements.StatusActive,
			PurchasedAt:     timeOrNil(p.CompletedAt),
		}
	}
}

func timeOrNil(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}
