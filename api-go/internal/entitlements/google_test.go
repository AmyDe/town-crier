package entitlements

import (
	"testing"
	"time"
)

func TestGoogle_ValuesMatchTheStoredStrings(t *testing.T) {
	t.Parallel()
	got := []string{string(SourceGoogle), string(SourceGoogleLifetime), string(RevokeOverlapGoogle), string(EventSourceGoogle)}
	want := []string{"google", "google_lifetime", "overlap_google", "google"}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("value %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestGoogle_GivesAccessForADayAfterThePeriodEnds(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	tests := []struct {
		name   string
		status Status
		end    time.Duration
		want   bool
	}{
		{"just ended", StatusActive, -23 * time.Hour, true},
		{"a day ago", StatusActive, -24 * time.Hour, false},
		{"expired status ignores the leeway", StatusExpired, -time.Hour, false},
		{"revoked status ignores the leeway", StatusRevoked, time.Hour, false},
	}
	for _, tt := range tests {
		g := Grant{Source: SourceGoogle, Tier: TierPro, BillingInterval: IntervalMonth, Status: tt.status, PeriodEnd: ptr(now.Add(tt.end))}
		if got := g.GivesAccessAt(now); got != tt.want {
			t.Errorf("%s: GivesAccessAt = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestProject_GoogleGrants(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	end := now.AddDate(0, 1, 0)
	sub := Grant{Source: SourceGoogle, ExternalID: "tok", Tier: TierPro, ProductID: "play_pro_monthly", BillingInterval: IntervalMonth, Status: StatusActive, PeriodEnd: &end, AutoRenew: true}

	got := Project(Cache{}, []Grant{sub}, now)

	if got.Tier != TierPro || got.SubscriptionProductID != "play_pro_monthly" || got.OriginalTransactionID != "" {
		t.Errorf("cache = %+v", got)
	}
	if got.SubscriptionAutoRenew == nil || !*got.SubscriptionAutoRenew {
		t.Errorf("auto renew = %v, want true", got.SubscriptionAutoRenew)
	}

	sub.AutoRenew = false
	if got = Project(Cache{}, []Grant{sub}, now); got.SubscriptionAutoRenew == nil || *got.SubscriptionAutoRenew {
		t.Errorf("auto renew = %v, want false", got.SubscriptionAutoRenew)
	}

	life := Grant{Source: SourceGoogleLifetime, ExternalID: "life", Tier: TierPro, ProductID: "play_pro_lifetime", BillingInterval: IntervalLifetime, Status: StatusActive}
	got = Project(Cache{}, []Grant{life}, now)
	if got.Tier != TierPro || got.LifetimeTier != TierPro || got.LifetimeOriginalTransactionID != "" || got.SubscriptionAutoRenew != nil {
		t.Errorf("lifetime cache = %+v", got)
	}
}

func TestUnrecorded_NeverSeedsOverAUserWhoHoldsAGoogleGrant(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	end := now.AddDate(0, 1, 0)
	seed := []Change{{
		Source: SourceGoogle, ExternalID: "tok2",
		Mutate: func(*Grant) *Grant {
			return &Grant{Tier: TierPro, BillingInterval: IntervalMonth, Status: StatusActive, PeriodEnd: &end}
		},
	}}
	held := []Grant{{Source: SourceGoogle, ExternalID: "tok1"}}

	if got := Unrecorded(held, seed, now); len(got) != 0 {
		t.Errorf("seeded %+v, want none", got)
	}
}
