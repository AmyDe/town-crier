package admin

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

func googleGrant(userID string, tier entitlements.Tier, interval entitlements.Interval, end time.Time) entitlements.Grant {
	g := stripeGrant(userID, tier, interval, end)
	g.Source = entitlements.SourceGoogle
	return g
}

func TestClassifyPaying_GooglePlayBuckets(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	future := now.Add(30 * 24 * time.Hour)
	oldAppleTxn, appleTxn := "lapsed-apple", "live-apple"
	playMonthly := "play_pro_monthly"

	personal := paidCandidate("auth0|g-personal", profiles.TierPersonal, &future, nil, nil)
	monthly := paidCandidate("auth0|g-monthly", profiles.TierPro, &future, nil, &oldAppleTxn)
	monthly.SubscriptionProductID = &playMonthly
	annual := paidCandidate("auth0|g-annual", profiles.TierPro, &future, nil, nil)
	lifetime := paidCandidate("auth0|g-life", profiles.TierPro, nil, nil, nil)
	trial := paidCandidate("auth0|g-trial", profiles.TierPro, &future, nil, nil)
	both := paidCandidate("auth0|both", profiles.TierPro, &future, nil, &appleTxn)

	cancelled := googleGrant("auth0|g-annual", entitlements.TierPro, entitlements.IntervalYear, future)
	cancelled.AutoRenew = false
	trialGrant := googleGrant("auth0|g-trial", entitlements.TierPro, entitlements.IntervalMonth, future)
	trialGrant.InTrial = true
	grants := map[string][]entitlements.Grant{
		"auth0|g-personal": {googleGrant("auth0|g-personal", entitlements.TierPersonal, entitlements.IntervalMonth, future)},
		"auth0|g-monthly":  {googleGrant("auth0|g-monthly", entitlements.TierPro, entitlements.IntervalMonth, future)},
		"auth0|g-annual":   {cancelled},
		"auth0|g-life":     {{UserID: "auth0|g-life", Source: entitlements.SourceGoogleLifetime, Tier: entitlements.TierPro, BillingInterval: entitlements.IntervalLifetime, Status: entitlements.StatusActive}},
		"auth0|g-trial":    {trialGrant},
		"auth0|both":       {googleGrant("auth0|both", entitlements.TierPro, entitlements.IntervalMonth, future)},
	}

	got := classifyPaying([]*profiles.UserProfile{personal, monthly, annual, lifetime, trial, both}, grants, now)

	want := statsPaying{
		EffectivePaid:  6,
		AppStore:       1,
		AppStoreByTier: statsAppStoreByTier{Pro: 1},
		GooglePlay:     3,
		Lifetime:       1,
		InTrial:        1,
		Plans: statsPlans{
			PersonalMonthly: statsPlan{Count: 1},
			ProMonthly:      statsPlan{Count: 2, RenewalUnknown: 1},
			ProAnnual:       statsPlan{Count: 1, RenewalOff: 1},
		},
		RenewalUnknown: 1,
	}
	if got != want {
		t.Errorf("classifyPaying =\n %+v\nwant\n %+v", got, want)
	}
}

func TestStats_ReportsGooglePlayPayers(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	future := now.Add(30 * 24 * time.Hour)
	store := &fakeAdminStore{
		candidates: []*profiles.UserProfile{paidCandidate("auth0|g", profiles.TierPro, &future, nil, nil)},
		stripe: map[string][]entitlements.Grant{
			"auth0|g": {googleGrant("auth0|g", entitlements.TierPro, entitlements.IntervalMonth, future)},
		},
	}
	h := newTestHandler(store, &fakeNotifCounts{}, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, now)

	rec := serve(t, h.stats, http.MethodGet, "/v1/admin/stats", "")

	if !strings.Contains(rec.Body.String(), `"stripe":0,"googlePlay":1,`) {
		t.Errorf("body = %s", rec.Body)
	}
}
