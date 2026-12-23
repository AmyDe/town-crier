package admin

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/notifications"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptions"
)

func TestStats_PassesExcludedUsersToReachReadersAndReportsSplit(t *testing.T) {
	t.Parallel()
	store := &fakeAdminStore{
		excludedIDs: []string{"auth0|x1", "auth0|x2"},
		stats:       profiles.UserStats{ExcludedByDomain: 3, ExcludedByFlag: 2},
	}
	notif := &fakeNotifCounts{totals: notifications.NotificationTotals{}}
	saved, devices := &fakeSavedCounts{}, &fakeDeviceCounts{}
	h := newTestHandler(store, notif, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, time.Now())
	h.savedCounts, h.deviceCounts = saved, devices

	rec := serve(t, h.stats, http.MethodGet, "/v1/admin/stats", "")

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"excluded":{"total":5,"byDomain":3,"byFlag":2}`) {
		t.Errorf("body = %s", rec.Body.String())
	}
	for name, got := range map[string][]string{"notifications": notif.gotExcluded, "saved": saved.gotExcluded, "devices": devices.gotExcluded} {
		if !reflect.DeepEqual(got, store.excludedIDs) {
			t.Errorf("%s readers got excluded %v, want %v", name, got, store.excludedIDs)
		}
	}
}

func stripeGrant(userID string, tier entitlements.Tier, interval entitlements.Interval, end time.Time) entitlements.Grant {
	return entitlements.Grant{
		UserID: userID, Source: entitlements.SourceStripe, Tier: tier, BillingInterval: interval,
		Status: entitlements.StatusActive, PeriodEnd: &end, AutoRenew: true,
	}
}

func TestClassifyPaying_StripeBuckets(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC)
	future := now.Add(30 * 24 * time.Hour)
	appleTxn := "apple-orig"

	stripeMonthly := paidCandidate("auth0|s-monthly", profiles.TierPro, &future, nil, nil)
	stripeAnnual := paidCandidate("auth0|s-annual", profiles.TierPro, &future, nil, nil)
	stripeLifetime := paidCandidate("auth0|s-life", profiles.TierPro, nil, nil, nil)
	stripeTrial := paidCandidate("auth0|s-trial", profiles.TierPersonal, &future, nil, nil)
	both := paidCandidate("auth0|both", profiles.TierPro, &future, nil, &appleTxn)
	expiredStripe := paidCandidate("auth0|s-expired", profiles.TierPro, &future, nil, nil)

	trial := stripeGrant("auth0|s-trial", entitlements.TierPersonal, entitlements.IntervalMonth, future)
	trial.InTrial = true
	expired := stripeGrant("auth0|s-expired", entitlements.TierPro, entitlements.IntervalMonth, now.Add(-72*time.Hour))
	annual := stripeGrant("auth0|s-annual", entitlements.TierPro, entitlements.IntervalYear, future)
	annual.AutoRenew = false
	grants := map[string][]entitlements.Grant{
		"auth0|s-monthly": {stripeGrant("auth0|s-monthly", entitlements.TierPro, entitlements.IntervalMonth, future)},
		"auth0|s-annual":  {annual},
		"auth0|s-life":    {{UserID: "auth0|s-life", Source: entitlements.SourceStripeLifetime, Tier: entitlements.TierPro, BillingInterval: entitlements.IntervalLifetime, Status: entitlements.StatusActive}},
		"auth0|s-trial":   {trial},
		"auth0|both":      {stripeGrant("auth0|both", entitlements.TierPro, entitlements.IntervalMonth, future)},
		"auth0|s-expired": {expired},
	}

	got := classifyPaying([]*profiles.UserProfile{stripeMonthly, stripeAnnual, stripeLifetime, stripeTrial, both, expiredStripe}, grants, now)

	want := statsPaying{
		EffectivePaid:  6,
		AppStore:       1,
		AppStoreByTier: statsAppStoreByTier{Pro: 1},
		Stripe:         2,
		Lifetime:       1,
		InTrial:        1,
		Comped:         1,
		Plans: statsPlans{
			ProMonthly: statsPlan{Count: 2, RenewalUnknown: 1},
			ProAnnual:  statsPlan{Count: 1, RenewalOff: 1},
		},
		RenewalUnknown: 1,
	}
	if got != want {
		t.Errorf("classifyPaying =\n %+v\nwant\n %+v", got, want)
	}
}

func TestClassifyPaying_AppleRenewalStatusFeedsPlans(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC)
	future := now.Add(30 * 24 * time.Hour)
	on, off := true, false
	personalProduct := subscriptions.ProductPersonalMonthly
	tx := func(s string) *string { return &s }

	personal := paidCandidate("auth0|p", profiles.TierPersonal, &future, nil, tx("p"))
	personal.SubscriptionProductID = &personalProduct
	personal.SubscriptionAutoRenew = &on
	annualOff := annualCandidate("auth0|ao", &future, tx("ao"))
	annualOff.SubscriptionAutoRenew = &off
	annualUnknown := annualCandidate("auth0|au", &future, tx("au"))

	got := classifyPaying([]*profiles.UserProfile{personal, annualOff, annualUnknown}, nil, now)

	if got.Plans.PersonalMonthly != (statsPlan{Count: 1}) {
		t.Errorf("personalMonthly = %+v", got.Plans.PersonalMonthly)
	}
	if got.Plans.ProAnnual != (statsPlan{Count: 2, RenewalOff: 1, RenewalUnknown: 1}) {
		t.Errorf("proAnnual = %+v", got.Plans.ProAnnual)
	}
	if got.RenewalUnknown != 1 {
		t.Errorf("renewalUnknown = %d, want 1", got.RenewalUnknown)
	}
}

func TestSetStatsExclusion(t *testing.T) {
	t.Parallel()
	p := freeProfile(t)
	tests := []struct {
		name     string
		body     string
		wantCode int
		wantBody string
		wantUser string
		wantFlag bool
	}{
		{name: "by email", body: `{"email":"u@example.com","excluded":true}`, wantCode: 200, wantBody: `{"userId":"auth0|u1","email":"u@example.com","excluded":true}`, wantUser: "auth0|u1", wantFlag: true},
		{name: "by user id clear", body: `{"userId":"auth0|u9","excluded":false}`, wantCode: 200, wantBody: `{"userId":"auth0|u9","email":"u@example.com","excluded":false}`, wantUser: "auth0|u9"},
		{name: "unknown email", body: `{"email":"nobody@example.com","excluded":true}`, wantCode: 404},
		{name: "unknown user id", body: `{"userId":"missing","excluded":true}`, wantCode: 404},
		{name: "both identifiers", body: `{"email":"u@example.com","userId":"auth0|u1","excluded":true}`, wantCode: 400},
		{name: "no identifier", body: `{"excluded":true}`, wantCode: 400},
		{name: "missing excluded", body: `{"email":"u@example.com"}`, wantCode: 400},
		{name: "bad json", body: `{`, wantCode: 400},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			email := "u@example.com"
			store := &fakeAdminStore{byEmail: map[string]*profiles.UserProfile{"u@example.com": p}, flagEmail: &email}
			h := newTestHandler(store, nil, &fakeTierSync{}, &fakeOfferStore{}, &fakeGenerator{}, time.Now())

			rec := serve(t, h.setStatsExclusion, http.MethodPut, "/v1/admin/users/stats-exclusion", tc.body)

			if rec.Code != tc.wantCode {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantCode)
			}
			if tc.wantCode != http.StatusOK {
				if store.setFlagCalls != 0 {
					t.Errorf("flag written despite error")
				}
				return
			}
			if rec.Body.String() != tc.wantBody {
				t.Errorf("body = %s, want %s", rec.Body.String(), tc.wantBody)
			}
			if store.setFlagUserID != tc.wantUser || store.setFlagValue != tc.wantFlag {
				t.Errorf("set (%q, %v), want (%q, %v)", store.setFlagUserID, store.setFlagValue, tc.wantUser, tc.wantFlag)
			}
		})
	}
}

func TestExcludedDomainEndpoints(t *testing.T) {
	t.Parallel()
	store := &fakeAdminStore{}
	mux := http.NewServeMux()
	Routes(mux, "k", store, nil, nil, nil, nil, &fakeTierSync{}, nil, &fakeOfferStore{}, &fakeGenerator{}, time.Now, slog.New(slog.DiscardHandler))

	do := func(method, target, body string) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
		req.Header.Set("X-Admin-Key", "k")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	if rec := do(http.MethodPut, "/v1/admin/stats/excluded-domains", `{"domain":" @Test.Example.COM "}`); rec.Code != 200 || rec.Body.String() != `{"domain":"test.example.com"}` {
		t.Fatalf("add: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodPut, "/v1/admin/stats/excluded-domains", `{"domain":"not a domain"}`); rec.Code != 400 {
		t.Errorf("invalid add status = %d, want 400", rec.Code)
	}
	rec := do(http.MethodGet, "/v1/admin/stats/excluded-domains", "")
	if rec.Code != 200 || rec.Body.String() != `{"domains":[{"domain":"test.example.com","createdAt":"2026-07-01T00:00:00Z"}]}` {
		t.Fatalf("list: %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(http.MethodDelete, "/v1/admin/stats/excluded-domains/Test.Example.com", ""); rec.Code != 200 {
		t.Fatalf("remove: %d", rec.Code)
	}
	if rec := do(http.MethodDelete, "/v1/admin/stats/excluded-domains/test.example.com", ""); rec.Code != 404 {
		t.Errorf("remove again status = %d, want 404", rec.Code)
	}
	if rec := do(http.MethodGet, "/v1/admin/stats/excluded-domains", ""); rec.Body.String() != `{"domains":[]}` {
		t.Errorf("empty list = %s", rec.Body.String())
	}
}

// A web subscriber keeps any old App Store transaction id on the users row.
func TestClassifyPaying_AStripePayerWithAnOldAppleTransaction(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC)
	future := now.Add(30 * 24 * time.Hour)
	appleTxn := "apple-orig"
	stripeProduct := "pro_annual"

	returned := paidCandidate("auth0|returned", profiles.TierPro, &future, nil, &appleTxn)
	returned.SubscriptionProductID = &stripeProduct
	trial := paidCandidate("auth0|trial", profiles.TierPersonal, &future, nil, &appleTxn)
	trialProduct := "personal_monthly"
	trial.SubscriptionProductID, trial.SubscriptionInTrial = &trialProduct, true
	trialGrant := stripeGrant("auth0|trial", entitlements.TierPersonal, entitlements.IntervalMonth, future)
	trialGrant.InTrial = true

	got := classifyPaying([]*profiles.UserProfile{returned, trial}, map[string][]entitlements.Grant{
		"auth0|returned": {stripeGrant("auth0|returned", entitlements.TierPro, entitlements.IntervalYear, future)},
		"auth0|trial":    {trialGrant},
	}, now)

	want := statsPaying{
		EffectivePaid: 2,
		Stripe:        1,
		InTrial:       1,
		Plans:         statsPlans{ProAnnual: statsPlan{Count: 1}},
	}
	if got != want {
		t.Errorf("classifyPaying =\n %+v\nwant\n %+v", got, want)
	}
}
