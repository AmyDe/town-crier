package entitlements

import (
	"testing"
	"time"
)

var now = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

func ptr(t time.Time) *time.Time { return &t }

func grant(source Source, tier Tier, mutate func(*Grant)) Grant {
	g := Grant{
		UserID:     "u1",
		Source:     source,
		ExternalID: string(source) + "-" + string(tier),
		Tier:       tier,
		Status:     StatusActive,
		PeriodEnd:  ptr(now.Add(30 * 24 * time.Hour)),
	}
	if mutate != nil {
		mutate(&g)
	}
	return g
}

func TestResolve_NoGrantsIsFree(t *testing.T) {
	t.Parallel()
	got := Resolve(nil, now)
	if got.Tier != TierFree || got.SubscriptionExpiry != nil || got.LifetimeTier != TierFree {
		t.Fatalf("Resolve(nil) = %+v", got)
	}
}

func TestResolve_SingleActiveGrant(t *testing.T) {
	t.Parallel()
	g := grant(SourceApple, TierPersonal, func(g *Grant) {
		g.ProductID = "personal_monthly"
		g.InTrial = true
		g.AutoRenew = true
	})
	got := Resolve([]Grant{g}, now)
	if got.Tier != TierPersonal || got.SubscriptionProductID != "personal_monthly" ||
		!got.SubscriptionInTrial || !got.AutoRenew || got.Source != SourceApple {
		t.Fatalf("Resolve = %+v", got)
	}
	if got.SubscriptionExpiry == nil || !got.SubscriptionExpiry.Equal(*g.PeriodEnd) {
		t.Fatalf("expiry = %v, want %v", got.SubscriptionExpiry, g.PeriodEnd)
	}
}

func TestResolve_ProBeatsPersonal(t *testing.T) {
	t.Parallel()
	got := Resolve([]Grant{
		grant(SourceApple, TierPersonal, nil),
		grant(SourceStripe, TierPro, nil),
	}, now)
	if got.Tier != TierPro || got.Source != SourceStripe {
		t.Fatalf("Resolve = %+v", got)
	}
}

func TestResolve_ExpiredProAndActivePersonal(t *testing.T) {
	t.Parallel()
	got := Resolve([]Grant{
		grant(SourceApple, TierPro, func(g *Grant) { g.Status = StatusExpired }),
		grant(SourceOfferCode, TierPersonal, nil),
	}, now)
	if got.Tier != TierPersonal || got.Source != SourceOfferCode {
		t.Fatalf("Resolve = %+v", got)
	}
}

func TestResolve_LifetimeBeatsLaterEndingSubscriptionOfSameTier(t *testing.T) {
	t.Parallel()
	got := Resolve([]Grant{
		grant(SourceStripe, TierPro, func(g *Grant) { g.PeriodEnd = ptr(now.Add(300 * 24 * time.Hour)) }),
		grant(SourceAppleLifetime, TierPro, func(g *Grant) {
			g.BillingInterval = IntervalLifetime
			g.PeriodEnd = nil
			g.ExternalID = "lifetime-otid"
			g.PurchasedAt = ptr(now.Add(-time.Hour))
		}),
	}, now)
	if got.Source != SourceAppleLifetime || got.SubscriptionExpiry != nil {
		t.Fatalf("Resolve = %+v", got)
	}
	if got.LifetimeTier != TierPro || got.LifetimeOriginalTransactionID != "lifetime-otid" ||
		got.LifetimePurchasedAt == nil {
		t.Fatalf("lifetime fields = %+v", got)
	}
}

func TestResolve_LatestEndWinsOnTierTie(t *testing.T) {
	t.Parallel()
	later := grant(SourceStripe, TierPro, func(g *Grant) { g.PeriodEnd = ptr(now.Add(90 * 24 * time.Hour)) })
	earlier := grant(SourceApple, TierPro, func(g *Grant) { g.PeriodEnd = ptr(now.Add(10 * 24 * time.Hour)) })
	got := Resolve([]Grant{earlier, later}, now)
	if got.Source != SourceStripe {
		t.Fatalf("winner = %s, want stripe", got.Source)
	}
}

func TestResolve_LifetimeTierIsHighestActiveLifetime(t *testing.T) {
	t.Parallel()
	got := Resolve([]Grant{
		grant(SourceAppleLifetime, TierPersonal, func(g *Grant) { g.BillingInterval = IntervalLifetime; g.PeriodEnd = nil }),
		grant(SourceStripeLifetime, TierPro, func(g *Grant) {
			g.BillingInterval = IntervalLifetime
			g.PeriodEnd = nil
			g.Status = StatusRevoked
		}),
	}, now)
	if got.LifetimeTier != TierPersonal {
		t.Fatalf("LifetimeTier = %s, want Personal", got.LifetimeTier)
	}
}

func TestGrant_GivesAccessAt(t *testing.T) {
	t.Parallel()
	end := now.Add(-time.Hour)
	tests := []struct {
		name string
		g    Grant
		at   time.Time
		want bool
	}{
		{"active before period end", grant(SourceApple, TierPro, nil), now, true},
		{"apple no leeway after period end", grant(SourceApple, TierPro, func(g *Grant) { g.PeriodEnd = &end }), now, false},
		{"apple at exact period end", grant(SourceApple, TierPro, func(g *Grant) { g.PeriodEnd = &end }), end, false},
		{"stripe within 24h leeway", grant(SourceStripe, TierPro, func(g *Grant) { g.PeriodEnd = &end }), now, true},
		{"stripe at leeway boundary", grant(SourceStripe, TierPro, func(g *Grant) { g.PeriodEnd = &end }), end.Add(24 * time.Hour), false},
		{"stripe after leeway", grant(SourceStripe, TierPro, func(g *Grant) { g.PeriodEnd = &end }), end.Add(24*time.Hour + time.Second), false},
		{"grace until future", grant(SourceApple, TierPro, func(g *Grant) {
			g.Status = StatusGrace
			g.PeriodEnd = &end
			g.GraceUntil = ptr(now.Add(time.Hour))
		}), now, true},
		{"grace until past", grant(SourceApple, TierPro, func(g *Grant) {
			g.Status = StatusGrace
			g.PeriodEnd = &end
			g.GraceUntil = ptr(now.Add(-time.Second))
		}), now, false},
		{"revoked never", grant(SourceApple, TierPro, func(g *Grant) { g.Status = StatusRevoked }), now, false},
		{"revoked lifetime never", grant(SourceStripeLifetime, TierPro, func(g *Grant) {
			g.Status = StatusRevoked
			g.BillingInterval = IntervalLifetime
		}), now, false},
		{"expired never", grant(SourceApple, TierPro, func(g *Grant) { g.Status = StatusExpired }), now, false},
		{"lifetime ignores period end", grant(SourceAppleLifetime, TierPro, func(g *Grant) {
			g.BillingInterval = IntervalLifetime
			g.PeriodEnd = &end
		}), now, true},
		{"admin without end", grant(SourceAdmin, TierPro, func(g *Grant) { g.PeriodEnd = nil }), now, true},
		{"offer code without end", grant(SourceOfferCode, TierPro, func(g *Grant) { g.PeriodEnd = nil }), now, true},
		{"stripe without any end", grant(SourceStripe, TierPro, func(g *Grant) { g.PeriodEnd = nil }), now, false},
		{"apple without any end", grant(SourceApple, TierPro, func(g *Grant) { g.PeriodEnd = nil }), now, false},
		{"stripe lifetime source without lifetime interval or end", grant(SourceStripeLifetime, TierPro, func(g *Grant) { g.PeriodEnd = nil }), now, false},
		{"apple lifetime source without lifetime interval or end", grant(SourceAppleLifetime, TierPro, func(g *Grant) { g.PeriodEnd = nil }), now, false},
		{"stripe bounded by grace alone", grant(SourceStripe, TierPro, func(g *Grant) {
			g.Status = StatusGrace
			g.PeriodEnd = nil
			g.GraceUntil = ptr(now.Add(time.Hour))
		}), now, true},
		{"apple past grace alone", grant(SourceApple, TierPro, func(g *Grant) {
			g.Status = StatusGrace
			g.PeriodEnd = nil
			g.GraceUntil = ptr(now.Add(-time.Second))
		}), now, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.g.GivesAccessAt(tc.at); got != tc.want {
				t.Fatalf("GivesAccessAt = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestResolve_StripeWinnerExpiryIncludesLeeway(t *testing.T) {
	t.Parallel()
	end := now.Add(-time.Hour)
	got := Resolve([]Grant{grant(SourceStripe, TierPro, func(g *Grant) { g.PeriodEnd = &end })}, now)
	want := end.Add(24 * time.Hour)
	if got.Tier != TierPro || got.SubscriptionExpiry == nil || !got.SubscriptionExpiry.Equal(want) {
		t.Fatalf("Resolve = %+v, want expiry %v", got, want)
	}
}

func TestResolve_GraceWinnerCarriesGraceExpiry(t *testing.T) {
	t.Parallel()
	end := now.Add(-time.Hour)
	graceEnd := now.Add(24 * time.Hour)
	got := Resolve([]Grant{grant(SourceApple, TierPro, func(g *Grant) {
		g.Status = StatusGrace
		g.PeriodEnd = &end
		g.GraceUntil = &graceEnd
	})}, now)
	if got.Tier != TierPro || got.GracePeriodExpiry == nil || !got.GracePeriodExpiry.Equal(graceEnd) {
		t.Fatalf("Resolve = %+v", got)
	}
}

func TestResolve_PaymentGrantWithoutAnyEndGivesNoAccess(t *testing.T) {
	t.Parallel()
	for _, source := range []Source{SourceStripe, SourceApple} {
		t.Run(string(source), func(t *testing.T) {
			t.Parallel()
			got := Resolve([]Grant{
				grant(source, TierPro, func(g *Grant) { g.PeriodEnd = nil }),
				grant(SourceOfferCode, TierPersonal, nil),
			}, now)
			if got.Tier != TierPersonal || got.Source != SourceOfferCode {
				t.Fatalf("Resolve = %+v", got)
			}
		})
	}
}

func TestResolve_GraceWithoutPeriodEndBoundsExpiry(t *testing.T) {
	t.Parallel()
	graceEnd := now.Add(24 * time.Hour)
	got := Resolve([]Grant{grant(SourceApple, TierPro, func(g *Grant) {
		g.Status = StatusGrace
		g.PeriodEnd = nil
		g.GraceUntil = &graceEnd
	})}, now)
	if got.SubscriptionExpiry == nil || !got.SubscriptionExpiry.Equal(graceEnd) {
		t.Fatalf("expiry = %v, want %v", got.SubscriptionExpiry, graceEnd)
	}
	if got.SubscriptionExpiry == &graceEnd {
		t.Fatal("expiry aliases the grant's grace_until")
	}
}
