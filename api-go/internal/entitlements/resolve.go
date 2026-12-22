package entitlements

import "time"

// Resolution is the effective entitlement calculated from a user's grants. It
// carries the values cached on the users row plus the winner's source and
// auto-renew flag.
type Resolution struct {
	Tier                          Tier
	SubscriptionExpiry            *time.Time
	GracePeriodExpiry             *time.Time
	SubscriptionProductID         string
	SubscriptionInTrial           bool
	LifetimeTier                  Tier
	LifetimeOriginalTransactionID string
	LifetimePurchasedAt           *time.Time
	Source                        Source
	AutoRenew                     bool
}

// Resolve picks the winning grant among those giving access at now: highest
// tier, then lifetime, then the latest end. It is pure and returns a Free
// resolution when no grant gives access.
func Resolve(grants []Grant, now time.Time) Resolution {
	res := Resolution{Tier: TierFree, LifetimeTier: TierFree}
	var winner *Grant
	for i := range grants {
		g := &grants[i]
		if !g.GivesAccessAt(now) {
			continue
		}
		if g.IsLifetime() {
			if g.Tier.rank() > res.LifetimeTier.rank() {
				res.LifetimeTier = g.Tier
			}
			if g.Source == SourceAppleLifetime {
				res.LifetimeOriginalTransactionID = g.ExternalID
				res.LifetimePurchasedAt = g.PurchasedAt
			}
		}
		if winner == nil || beats(*g, *winner) {
			winner = g
		}
	}
	if winner == nil {
		return res
	}
	res.Tier = winner.Tier
	res.SubscriptionProductID = winner.ProductID
	res.SubscriptionInTrial = winner.InTrial
	res.Source = winner.Source
	res.AutoRenew = winner.AutoRenew
	if !winner.IsLifetime() {
		switch {
		case winner.PeriodEnd != nil:
			e := winner.PeriodEnd.Add(winner.leeway())
			res.SubscriptionExpiry = &e
		case winner.GraceUntil != nil:
			// A nil expiry on a paid tier means "no end" to readers of the cache.
			e := *winner.GraceUntil
			res.SubscriptionExpiry = &e
		}
		res.GracePeriodExpiry = winner.GraceUntil
	}
	return res
}

func beats(a, b Grant) bool {
	if a.Tier.rank() != b.Tier.rank() {
		return a.Tier.rank() > b.Tier.rank()
	}
	if a.IsLifetime() != b.IsLifetime() {
		return a.IsLifetime()
	}
	aEnd, aBounded := a.effectiveEnd()
	bEnd, bBounded := b.effectiveEnd()
	if aBounded != bBounded {
		return !aBounded
	}
	return aBounded && aEnd.After(bEnd)
}
