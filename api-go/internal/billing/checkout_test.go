package billing

import (
	"encoding/json"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

func (f *fixture) checkout(plan string) (int, errorResponse, string) {
	rec := serve(f.mux, http.MethodPost, "/v1/billing/checkout", `{"plan":"`+plan+`"}`, nil)
	var body struct {
		errorResponse
		URL string `json:"url"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	return rec.Code, body.errorResponse, body.URL
}

func paidGrant(source entitlements.Source, autoRenew bool) entitlements.Grant {
	end := testNow.AddDate(0, 0, 10)
	g := entitlements.Grant{ID: 1, UserID: userID, Source: source, ExternalID: "x1", Tier: entitlements.TierPersonal,
		BillingInterval: entitlements.IntervalMonth, Status: entitlements.StatusActive, PeriodEnd: &end, AutoRenew: autoRenew}
	if source == entitlements.SourceAppleLifetime || source == entitlements.SourceStripeLifetime {
		g.BillingInterval, g.PeriodEnd = entitlements.IntervalLifetime, nil
	}
	return g
}

func TestCheckout_Eligibility(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		grant  entitlements.Grant
		status int
		source string
	}{
		"renewing apple":     {paidGrant(entitlements.SourceApple, true), 409, "apple"},
		"renewing stripe":    {paidGrant(entitlements.SourceStripe, true), 409, "stripe"},
		"apple lifetime":     {paidGrant(entitlements.SourceAppleLifetime, false), 409, "apple_lifetime"},
		"stripe lifetime":    {paidGrant(entitlements.SourceStripeLifetime, false), 409, "stripe_lifetime"},
		"cancelled apple":    {paidGrant(entitlements.SourceApple, false), 200, ""},
		"offer code":         {paidGrant(entitlements.SourceOfferCode, false), 200, ""},
		"admin":              {paidGrant(entitlements.SourceAdmin, false), 200, ""},
		"expired apple plan": {entitlements.Grant{Source: entitlements.SourceApple, Status: entitlements.StatusExpired, AutoRenew: true}, 200, ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.ledger.grants = []entitlements.Grant{tc.grant}

			status, body, url := f.checkout(PlanProMonthly)

			if status != tc.status || body.Source != tc.source {
				t.Fatalf("got %d %+v", status, body)
			}
			if status == 409 && (body.Code != "already_subscribed" || len(f.stripe.calls) != 0) {
				t.Errorf("body = %+v, calls = %v", body, f.stripe.calls)
			}
			if status == 200 && url == "" {
				t.Error("no url")
			}
		})
	}
}

func TestCheckout_UsersRowBlocksAnApplePurchaseTheLedgerDoesNotHold(t *testing.T) {
	t.Parallel()
	later, otid, product := testNow.AddDate(0, 1, 0), "otid", "uk.towncrierapp.pro.monthly"
	f := newFixture(t)
	p := f.users.profile
	p.Tier, p.SubscriptionExpiry, p.OriginalTransactionID, p.SubscriptionProductID = profiles.TierPro, &later, &otid, &product

	if status, body, _ := f.checkout(PlanProAnnual); status != 409 || body.Source != "apple" {
		t.Errorf("got %d %+v", status, body)
	}
}

var (
	usedTrial    = []entitlements.Grant{{Source: entitlements.SourceApple, Status: entitlements.StatusExpired, HadTrial: true}}
	refusedTrial = []entitlements.Grant{{Source: entitlements.SourceStripe, Status: entitlements.StatusRevoked,
		RevokeReason: entitlements.RevokeNonUKCard, HadTrial: true}}
)

func TestCheckout_SessionParamsAndTrial(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		plan   string
		grants []entitlements.Grant
		trial  int64
		price  string
	}{
		"personal":          {PlanPersonalMonthly, nil, 7, "price_p"},
		"pro monthly":       {PlanProMonthly, nil, 7, "price_m"},
		"pro annual":        {PlanProAnnual, nil, 7, "price_a"},
		"lifetime":          {PlanProLifetime, nil, 0, "price_l"},
		"had a trial":       {PlanPersonalMonthly, usedTrial, 0, "price_p"},
		"had a trial, year": {PlanProAnnual, usedTrial, 0, "price_a"},
		"refused card":      {PlanProMonthly, refusedTrial, 7, "price_m"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.ledger.grants = tc.grants

			if status, _, _ := f.checkout(tc.plan); status != 200 {
				t.Fatalf("status = %d", status)
			}

			want := SessionParams{CustomerID: "cus_new1", UserID: userID, Plan: tc.plan, PriceID: tc.price,
				Lifetime: tc.plan == PlanProLifetime, TrialDays: tc.trial,
				SuccessURL: "https://web.example/settings?checkout=success",
				CancelURL:  "https://web.example/settings?checkout=cancelled",
				TermsURL:   "https://web.example/legal/terms"}
			if f.stripe.sessions[0] != want {
				t.Errorf("params = %+v, want %+v", f.stripe.sessions[0], want)
			}
			if e := f.ledger.events[0]; e.Source != entitlements.EventSourceCheckout || e.EventType != checkoutCreated || e.GrantExternalID != "cs_"+tc.plan {
				t.Errorf("event = %+v", e)
			}
		})
	}
}

func TestCheckout_CustomerIsCreatedOnceAndReused(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	f.checkout(PlanProMonthly)
	f.checkout(PlanProMonthly)
	f.checkout(PlanProAnnual)

	if got := f.stripe.did("customer"); len(got) != 1 || got[0] != "customer u1 a@example.com" {
		t.Errorf("customer calls = %v", got)
	}
	keys := f.stripe.sessionKeys
	if keys[0] != keys[1] || keys[0] == keys[2] {
		t.Errorf("a double click must reuse the key and a plan change must not: %v", keys)
	}
}

func TestCheckout_KeyChangesAfterAPurchaseAndLater(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.checkout(PlanProMonthly)
	f.ledger.grants = []entitlements.Grant{{Source: entitlements.SourceStripe, ExternalID: "sub_old", Status: entitlements.StatusExpired}}
	f.checkout(PlanProMonthly)
	f.svc.now = func() time.Time { return testNow.Add(time.Hour) }
	f.checkout(PlanProMonthly)

	keys := f.stripe.sessionKeys
	if keys[0] == keys[1] || keys[1] == keys[2] {
		t.Errorf("keys = %v", keys)
	}
}

func TestCheckout_ReplacesADeletedCustomer(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	gone := "cus_gone"
	f.users.profile.StripeCustomerID, f.stripe.missingCustomer = &gone, gone

	status, _, _ := f.checkout(PlanProMonthly)

	if status != 200 || *f.users.profile.StripeCustomerID != "cus_new1" || f.stripe.sessions[0].CustomerID != "cus_new1" {
		t.Errorf("status = %d, profile = %v", status, f.users.profile.StripeCustomerID)
	}
}

func TestCheckout_UnknownPlanAndBadBody(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	if status, body, _ := f.checkout("gold"); status != 400 || body.Code != "invalid_plan" {
		t.Errorf("got %d %+v", status, body)
	}
	if rec := serve(f.mux, http.MethodPost, "/v1/billing/checkout", "{", nil); rec.Code != 400 {
		t.Errorf("status = %d", rec.Code)
	}
}

func TestPortal(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	rec := serve(f.mux, http.MethodPost, "/v1/billing/portal", "", nil)
	if rec.Code != 404 || rec.Body.String() != `{"error":"no_billing_account","code":"no_billing_account","message":"There is no billing account."}` {
		t.Errorf("got %d %s", rec.Code, rec.Body)
	}

	customer := "cus_1"
	f.users.profile.StripeCustomerID = &customer
	rec = serve(f.mux, http.MethodPost, "/v1/billing/portal", "", nil)
	if rec.Code != 200 || rec.Body.String() != `{"url":"https://portal.example"}` {
		t.Errorf("got %d %s", rec.Code, rec.Body)
	}
	if got := f.stripe.did("portal"); got[0] != "portal cus_1 https://web.example/settings" {
		t.Errorf("calls = %v", got)
	}
}

func TestBillingOff(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	Routes(mux, nil, nil)
	for _, path := range []string{"/v1/billing/checkout", "/v1/billing/portal", "/v1/webhooks/stripe"} {
		rec := serve(mux, http.MethodPost, path, `{}`, nil)
		if rec.Code != 503 || rec.Body.String() != `{"error":"billing_unavailable","code":"billing_unavailable","message":"Web billing is not available."}` {
			t.Errorf("%s = %d %s", path, rec.Code, rec.Body)
		}
	}
	rec := serve(mux, http.MethodGet, "/v1/billing/status", "", nil)
	if rec.Code != 200 || rec.Body.String() != `{"available":false,"lastCheckoutOutcome":null,"trialAvailable":false}` {
		t.Errorf("status = %d %s", rec.Code, rec.Body)
	}
}

func TestStatus(t *testing.T) {
	t.Parallel()
	event := func(typ, session string, age time.Duration) entitlements.Event {
		return entitlements.Event{Source: entitlements.EventSourceCheckout, EventType: typ, GrantExternalID: session, OccurredAt: testNow.Add(-age)}
	}
	for name, tc := range map[string]struct {
		events []entitlements.Event
		want   string
	}{
		"no checkout": {nil, "null"},
		"pending":     {[]entitlements.Event{event(checkoutCreated, "cs_1", time.Minute)}, `"pending"`},
		"active": {[]entitlements.Event{event(checkoutCreated, "cs_1", time.Hour),
			event(checkoutCompleted, "cs_1", time.Minute)}, `"active"`},
		"rejected": {[]entitlements.Event{event(checkoutCreated, "cs_1", time.Hour),
			event(checkoutRejectedNonUK, "cs_1", time.Minute)}, `"rejected_non_uk_card"`},
		"an older purchase is not the newer checkout's": {[]entitlements.Event{event(checkoutCreated, "cs_1", time.Hour),
			event(checkoutCompleted, "cs_1", time.Hour), event(checkoutCreated, "cs_2", time.Minute)}, `"pending"`},
		"abandoned": {[]entitlements.Event{event(checkoutCreated, "cs_1", 25*time.Hour)}, "null"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.ledger.events = tc.events

			rec := serve(f.mux, http.MethodGet, "/v1/billing/status", "", nil)

			if want := `{"available":true,"lastCheckoutOutcome":` + tc.want + `,"trialAvailable":true}`; rec.Code != 200 || rec.Body.String() != want {
				t.Errorf("got %d %s, want %s", rec.Code, rec.Body, want)
			}
		})
	}
}

func TestStatus_TrialAvailable(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		grants []entitlements.Grant
		err    error
		want   string
	}{
		"no grants":           {nil, nil, "true"},
		"trial used":          {usedTrial, nil, "false"},
		"trial on a bad card": {refusedTrial, nil, "true"},
		"ledger failure":      {nil, errors.New("down"), "false"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.ledger.grants, f.ledger.err = tc.grants, tc.err

			rec := serve(f.mux, http.MethodGet, "/v1/billing/status", "", nil)

			if want := `{"available":true,"lastCheckoutOutcome":null,"trialAvailable":` + tc.want + `}`; rec.Code != 200 || rec.Body.String() != want {
				t.Errorf("got %d %s, want %s", rec.Code, rec.Body, want)
			}
		})
	}
}

func TestStatus_ScheduledChange(t *testing.T) {
	t.Parallel()
	end := testNow.AddDate(0, 0, 7)
	grant := func(mutate func(*entitlements.Grant)) entitlements.Grant {
		g := entitlements.Grant{UserID: userID, Source: entitlements.SourceStripe, ExternalID: "sub_1", Tier: entitlements.TierPro,
			BillingInterval: entitlements.IntervalMonth, Status: entitlements.StatusActive, PeriodEnd: &end, AutoRenew: true}
		mutate(&g)
		return g
	}
	toPersonal := map[string]ScheduledPrice{"sub_1": {PriceID: "price_p", StartsAt: end}}
	none := `{"available":true,"lastCheckoutOutcome":null,"trialAvailable":true}`
	for name, tc := range map[string]struct {
		grant     entitlements.Grant
		scheduled map[string]ScheduledPrice
		failOn    map[string]error
		want      string
		fetches   int
	}{
		"waiting": {grant(func(*entitlements.Grant) {}), toPersonal, nil,
			`{"available":true,"lastCheckoutOutcome":null,"trialAvailable":true,"scheduledChange":{"plan":"personal_monthly","startsAt":"2026-12-30T12:30:00+00:00"}}`, 1},
		"none":           {grant(func(*entitlements.Grant) {}), nil, nil, none, 1},
		"unknown price":  {grant(func(*entitlements.Grant) {}), map[string]ScheduledPrice{"sub_1": {PriceID: "price_x", StartsAt: end}}, nil, none, 1},
		"stripe is down": {grant(func(*entitlements.Grant) {}), toPersonal, map[string]error{"schedule": errors.New("down")}, none, 1},
		"cancelled":      {grant(func(g *entitlements.Grant) { g.AutoRenew = false }), toPersonal, nil, none, 0},
		"ended":          {grant(func(g *entitlements.Grant) { g.Status = entitlements.StatusExpired }), toPersonal, nil, none, 0},
		"app store":      {grant(func(g *entitlements.Grant) { g.Source = entitlements.SourceApple }), toPersonal, nil, none, 0},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.ledger.grants = []entitlements.Grant{tc.grant}
			f.stripe.scheduled, f.stripe.failOn = tc.scheduled, tc.failOn

			rec := serve(f.mux, http.MethodGet, "/v1/billing/status", "", nil)

			if rec.Code != 200 || rec.Body.String() != tc.want {
				t.Errorf("got %d %s, want %s", rec.Code, rec.Body, tc.want)
			}
			if got := len(f.stripe.did("fetch schedule")); got != tc.fetches {
				t.Errorf("schedule fetches = %d, want %d", got, tc.fetches)
			}
		})
	}
}
