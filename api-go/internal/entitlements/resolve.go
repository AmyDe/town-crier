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
	for _, g := range grants {
		if !g.IsLifetime() || !g.GivesAccessAt(now) {
			continue
		}
		if g.Tier.rank() > res.LifetimeTier.rank() {
			res.LifetimeTier = g.Tier
		}
		if g.Source == SourceAppleLifetime {
			res.LifetimeOriginalTransactionID = g.ExternalID
			res.LifetimePurchasedAt = g.PurchasedAt
		}
	}
	w := winner(grants, now)
	if w == nil {
		return res
	}
	res.Tier = w.Tier
	res.SubscriptionProductID = w.ProductID
	res.SubscriptionInTrial = w.InTrial
	res.Source = w.Source
	res.AutoRenew = w.AutoRenew
	if !w.IsLifetime() {
		switch {
		case w.PeriodEnd != nil:
			e := w.PeriodEnd.Add(w.leeway())
			res.SubscriptionExpiry = &e
		case w.GraceUntil != nil:
			// A nil expiry on a paid tier means "no end" to readers of the cache.
			e := *w.GraceUntil
			res.SubscriptionExpiry = &e
		}
		res.GracePeriodExpiry = w.GraceUntil
	}
	return res
}

// winner returns the grant that decides the entitlement at now, or nil when no
// grant gives access.
func winner(grants []Grant, now time.Time) *Grant {
	var best *Grant
	for i := range grants {
		g := &grants[i]
		if g.GivesAccessAt(now) && (best == nil || beats(*g, *best)) {
			best = g
		}
	}
	return best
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
