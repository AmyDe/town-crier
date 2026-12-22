package entitlements

import (
	"slices"
	"testing"
	"time"
)

func TestCompare(t *testing.T) {
	t.Parallel()
	future := ptr(now.Add(30 * 24 * time.Hour))
	later := ptr(now.Add(40 * 24 * time.Hour))
	past := ptr(now.Add(-time.Hour))

	paid := func(mutate func(*Cache)) Cache {
		c := Cache{Tier: TierPro, SubscriptionExpiry: future, SubscriptionProductID: "pro_monthly", LifetimeTier: TierFree}
		if mutate != nil {
			mutate(&c)
		}
		return c
	}
	resolved := func(mutate func(*Resolution)) Resolution {
		r := Resolution{Tier: TierPro, SubscriptionExpiry: future, SubscriptionProductID: "pro_monthly", LifetimeTier: TierFree}
		if mutate != nil {
			mutate(&r)
		}
		return r
	}
	free := Resolution{Tier: TierFree, LifetimeTier: TierFree}
	lifetime := Resolution{Tier: TierPro, LifetimeTier: TierPro}

	tests := []struct {
		name  string
		cache Cache
		res   Resolution
		want  []string
	}{
		{"identical paid", paid(nil), resolved(nil), nil},
		{"both free", Cache{Tier: TierFree, LifetimeTier: TierFree}, free, nil},
		{"zero cache tiers are free", Cache{}, free, nil},
		{"lapsed stored paid tier is free", paid(func(c *Cache) { c.SubscriptionExpiry = past; c.SubscriptionInTrial = true }), free, nil},
		{"expiry equal to now is lapsed", paid(func(c *Cache) { c.SubscriptionExpiry = ptr(now) }), free, nil},
		{"lapsed expiry with live grace is paid", paid(func(c *Cache) { c.SubscriptionExpiry = past; c.GracePeriodExpiry = future }),
			resolved(func(r *Resolution) { r.SubscriptionExpiry = past; r.GracePeriodExpiry = future }), nil},
		{"tier differs", paid(func(c *Cache) { c.Tier = TierPersonal }), resolved(nil), []string{"tier"}},
		{"ledger free, cache paid", paid(nil), free, []string{"tier", "access_end"}},
		{"cache free, ledger paid", Cache{Tier: TierFree}, resolved(nil), []string{"tier", "access_end"}},
		{"expiry differs", paid(nil), resolved(func(r *Resolution) { r.SubscriptionExpiry = later }), []string{"access_end"}},
		{"nil expiry means no end", paid(func(c *Cache) { c.SubscriptionExpiry = nil }), resolved(nil), []string{"access_end"}},
		{"nil expiry ignores grace", paid(func(c *Cache) { c.SubscriptionExpiry = nil; c.GracePeriodExpiry = future }),
			resolved(func(r *Resolution) { r.SubscriptionExpiry = nil }), nil},
		{"access end is the later of expiry and grace", paid(func(c *Cache) { c.GracePeriodExpiry = later }),
			resolved(func(r *Resolution) { r.SubscriptionExpiry = later }), nil},
		{"sub-microsecond difference", paid(func(c *Cache) { c.SubscriptionExpiry = ptr(future.Add(999 * time.Nanosecond)) }), resolved(nil), nil},
		{"microsecond difference", paid(func(c *Cache) { c.SubscriptionExpiry = ptr(future.Add(time.Microsecond)) }), resolved(nil), []string{"access_end"}},
		{"same instant other zone", paid(func(c *Cache) { c.SubscriptionExpiry = ptr(future.In(time.FixedZone("x", 3600))) }), resolved(nil), nil},
		{"lifetime holder with running monthly of same tier",
			Cache{Tier: TierPro, SubscriptionExpiry: future, SubscriptionProductID: "pro_monthly", SubscriptionInTrial: true, LifetimeTier: TierPro},
			lifetime, nil},
		{"lifetime tier differs", paid(nil), resolved(func(r *Resolution) { r.LifetimeTier = TierPersonal }), []string{"lifetime_tier"}},
		{"lower lifetime under a running subscription",
			paid(func(c *Cache) { c.LifetimeTier = TierPersonal }),
			resolved(func(r *Resolution) { r.LifetimeTier = TierPersonal }), nil},
		{"lifetime floor over a lapsed higher subscription",
			Cache{Tier: TierPro, SubscriptionExpiry: past, LifetimeTier: TierPersonal},
			Resolution{Tier: TierPersonal, LifetimeTier: TierPersonal}, nil},
		{"product differs", paid(func(c *Cache) { c.SubscriptionProductID = "pro_annual" }), resolved(nil), []string{"product_id"}},
		{"trial differs", paid(func(c *Cache) { c.SubscriptionInTrial = true }), resolved(nil), []string{"in_trial"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := compare(tt.cache, tt.res, now)
			if !slices.Equal(got.Fields, tt.want) {
				t.Fatalf("fields = %v, want %v", got.Fields, tt.want)
			}
		})
	}
}

func TestCompare_ReportsEffectiveOldAndNew(t *testing.T) {
	t.Parallel()
	end := now.Add(time.Hour)
	got := compare(
		Cache{Tier: TierPro, SubscriptionExpiry: ptr(now.Add(-time.Hour))},
		Resolution{Tier: TierPersonal, SubscriptionExpiry: &end},
		now)
	if got.Old.Tier != TierFree || got.Old.AccessEnd != nil {
		t.Errorf("old = %+v", got.Old)
	}
	if got.New.Tier != TierPersonal || got.New.AccessEnd == nil || !got.New.AccessEnd.Equal(end) {
		t.Errorf("new = %+v", got.New)
	}
}
