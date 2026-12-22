package entitlements

import "time"

// Cache is the subscription state stored on a users row, which the ledger is
// compared against. Empty strings and nil pointers stand for NULL columns.
type Cache struct {
	Tier                          Tier
	SubscriptionExpiry            *time.Time
	GracePeriodExpiry             *time.Time
	SubscriptionProductID         string
	SubscriptionInTrial           bool
	SubscriptionAutoRenew         *bool
	OriginalTransactionID         string
	LifetimeTier                  Tier
	LifetimeOriginalTransactionID string
	LifetimePurchasedAt           *time.Time
}

// accessState is what a user can actually use at one instant. A nil AccessEnd
// means access has no end, including when there is no paid access at all.
type accessState struct {
	Tier      Tier       `json:"tier"`
	AccessEnd *time.Time `json:"accessEnd"`
}

type comparison struct {
	Old, New accessState
	Fields   []string
}

// effective applies the same rules as profiles.UserProfile.EffectiveTier.
func (c Cache) effective(now time.Time) accessState {
	sub := TierFree
	live := func(t *time.Time) bool { return t != nil && t.After(now) }
	if c.Tier.rank() > 0 && (c.SubscriptionExpiry == nil || live(c.SubscriptionExpiry) || live(c.GracePeriodExpiry)) {
		sub = c.Tier
	}
	lifetime := c.LifetimeTier.normalised()
	out := accessState{Tier: sub}
	if lifetime.rank() > out.Tier.rank() {
		out.Tier = lifetime
	}
	if c.SubscriptionExpiry == nil || lifetime.rank() >= out.Tier.rank() {
		return out
	}
	end := *c.SubscriptionExpiry
	if c.GracePeriodExpiry != nil && c.GracePeriodExpiry.After(end) {
		end = *c.GracePeriodExpiry
	}
	end = end.UTC().Truncate(time.Microsecond)
	out.AccessEnd = &end
	return out
}

func (t Tier) normalised() Tier {
	if t.rank() == 0 {
		return TierFree
	}
	return t
}

// compare reports which parts of the cached state the ledger disagrees with.
func compare(c Cache, res Resolution, now time.Time) comparison {
	ledger := Cache{
		Tier:               res.Tier,
		SubscriptionExpiry: res.SubscriptionExpiry,
		GracePeriodExpiry:  res.GracePeriodExpiry,
		LifetimeTier:       res.LifetimeTier,
	}
	out := comparison{Old: c.effective(now), New: ledger.effective(now)}
	if out.Old.Tier == TierFree && out.New.Tier == TierFree {
		return out
	}
	differs := func(field string, d bool) {
		if d {
			out.Fields = append(out.Fields, field)
		}
	}
	differs("tier", out.Old.Tier != out.New.Tier)
	differs("lifetime_tier", c.LifetimeTier.normalised() != res.LifetimeTier.normalised())
	differs("access_end", !sameInstant(out.Old.AccessEnd, out.New.AccessEnd))

	lifetimeWins := res.LifetimeTier.rank() >= res.Tier.rank()
	if out.Old.Tier != TierFree && out.New.Tier != TierFree && !lifetimeWins {
		differs("product_id", c.SubscriptionProductID != res.SubscriptionProductID)
		differs("in_trial", c.SubscriptionInTrial != res.SubscriptionInTrial)
	}
	return out
}

func sameInstant(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}
