package playbilling

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
)

func purchases(pairs ...string) string {
	var items []string
	for i := 0; i < len(pairs); i += 2 {
		items = append(items, `{"productId":"`+pairs[i]+`","purchaseToken":"`+pairs[i+1]+`"}`)
	}
	return `{"purchases":[` + strings.Join(items, ",") + `]}`
}

type verifyBody struct {
	Error              string         `json:"error"`
	Message            string         `json:"message"`
	Tier               string         `json:"tier"`
	SubscriptionExpiry *string        `json:"subscriptionExpiry"`
	Entitlements       []string       `json:"entitlements"`
	WatchZoneLimit     int            `json:"watchZoneLimit"`
	InTrial            bool           `json:"inTrial"`
	SubscriptionSource *string        `json:"subscriptionSource"`
	Purchases          []itemResponse `json:"purchases"`
}

func (f *fixture) verify(t *testing.T, body string) (int, verifyBody) {
	t.Helper()
	rec := serve(f.mux, userID, body)
	var out verifyBody
	if rec.Body.Len() > 0 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("decode %q: %v", rec.Body.String(), err)
		}
	}
	return rec.Code, out
}

func TestVerify_Success(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := activeSub(ProductPro, "monthly")
	s.Items[0].FreeTrial = true
	f.play.subs["tok"] = s

	status, got := f.verify(t, `{"extra":1,"purchases":[{"productId":"uk.towncrierapp.pro","purchaseToken":"tok","more":true}]}`)

	if status != http.StatusOK || got.Tier != "Pro" || !got.InTrial || got.SubscriptionSource == nil || *got.SubscriptionSource != "google" {
		t.Fatalf("%d %+v", status, got)
	}
	if got.SubscriptionExpiry == nil || *got.SubscriptionExpiry != "2027-01-30T12:30:00+00:00" || got.WatchZoneLimit == 0 || len(got.Entitlements) == 0 {
		t.Errorf("expiry = %v, limit = %d, entitlements = %v", got.SubscriptionExpiry, got.WatchZoneLimit, got.Entitlements)
	}
	if !slices.Equal(got.Purchases, []itemResponse{{ProductID: ProductPro, State: StateActive, Acknowledged: true}}) {
		t.Errorf("purchases = %+v", got.Purchases)
	}
}

func TestVerify_LifetimeGivesNoTrial(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := activeSub(ProductPro, "monthly")
	s.Items[0].FreeTrial = true
	f.play.subs["tok"] = s
	f.play.products["life"] = boughtLifetime()

	status, got := f.verify(t, purchases(ProductPro, "tok", ProductLifetime, "life"))

	if status != http.StatusOK || got.InTrial || *got.SubscriptionSource != "google_lifetime" {
		t.Errorf("%d %+v", status, got)
	}
}

func TestVerify_Statuses(t *testing.T) {
	t.Parallel()
	mine := activeSub(ProductPro, "monthly")
	test := mine
	test.Test = true
	pending := mine
	pending.State = statePending
	over := mine
	over.State = stateExpired
	setup := func(f *fixture) {
		f.play.subs["mine"], f.play.subs["test"], f.play.subs["pending"], f.play.subs["over"] = mine, test, pending, over
		f.play.subs["theirs"] = mine
		f.ledger.grants = []entitlements.Grant{seedGrant(otherID, "theirs", entitlements.SourceGoogle)}
		f.play.failOn["get down"] = ErrUnavailable
	}

	for name, tc := range map[string]struct {
		body   string
		status int
		code   string
		states []State
	}{
		"not json":            {body: "{", status: 400, code: "malformed_request"},
		"no purchases":        {body: `{"purchases":[]}`, status: 400, code: "malformed_request"},
		"too many":            {body: purchases(slices.Repeat([]string{ProductPro, "mine"}, 11)...), status: 400, code: "malformed_request"},
		"empty token":         {body: purchases(ProductPro, ""), status: 400, code: "malformed_request"},
		"token too long":      {body: purchases(ProductPro, strings.Repeat("a", 2049)), status: 400, code: "malformed_request"},
		"body too large":      {body: `{"pad":"` + strings.Repeat("a", 64<<10) + `"}`, status: 400, code: "malformed_request"},
		"unknown token":       {body: purchases(ProductPro, "nothing"), status: 400, code: "invalid_purchase"},
		"unknown product id":  {body: purchases("other", "mine"), status: 400, code: "invalid_purchase"},
		"test purchase":       {body: purchases(ProductPro, "test"), status: 400, code: "invalid_purchase"},
		"claimed":             {body: purchases(ProductPro, "theirs"), status: 409, code: "transaction_already_claimed"},
		"claimed and unknown": {body: purchases(ProductPro, "theirs", ProductPro, "nothing"), status: 409, code: "transaction_already_claimed"},
		"google down":         {body: purchases(ProductPro, "down", ProductPro, "mine"), status: 503, code: "store_unavailable"},
		"pending":             {body: purchases(ProductPro, "pending"), status: 200, states: []State{StatePending}},
		"expired":             {body: purchases(ProductPro, "over"), status: 200, states: []State{StateInactive}},
		"mixed restore": {body: purchases(ProductPro, "theirs", ProductPro, "nothing", ProductPro, "mine"), status: 200,
			states: []State{StateClaimed, StateInactive, StateActive}},
	} {
		f := newFixture(t)
		setup(f)

		status, got := f.verify(t, tc.body)

		if status != tc.status || got.Error != tc.code {
			t.Errorf("%s: %d %q", name, status, got.Error)
			continue
		}
		if tc.code != "" && (got.Message == "" || strings.Contains(got.Message, "mine") || strings.Contains(got.Message, "theirs")) {
			t.Errorf("%s: message = %q", name, got.Message)
		}
		states := make([]State, 0, len(got.Purchases))
		for _, p := range got.Purchases {
			states = append(states, p.State)
		}
		if !slices.Equal(states, tc.states) {
			t.Errorf("%s: states = %v", name, states)
		}
	}
}

func TestVerify_AttemptsEveryPurchaseWhenGoogleFails(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.play.subs["mine"] = activeSub(ProductPro, "monthly")
	f.play.failOn["get down"] = ErrUnavailable

	status, _ := f.verify(t, purchases(ProductPro, "down", ProductPro, "mine"))

	if status != 503 || f.ledger.grant("mine").Status != entitlements.StatusActive {
		t.Errorf("status = %d, grants = %+v", status, f.ledger.grants)
	}
}

func TestVerify_ClaimedIsAppliedForTheOwnerOnly(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	s := activeSub(ProductPro, "monthly")
	s.AccountID = othersID
	f.play.subs["tok"] = s

	status, _ := f.verify(t, purchases(ProductPro, "tok"))

	if status != 409 || f.ledger.grant("tok").UserID != otherID || len(f.play.did("ack")) != 1 || len(f.ledger.userGrants(userID)) != 0 {
		t.Errorf("status = %d, grants = %+v, calls = %v", status, f.ledger.grants, f.play.calls)
	}
}

func TestVerify_AcknowledgeFailureStillAnswers200(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.play.subs["tok"] = activeSub(ProductPro, "monthly")
	f.play.failOn["ack "+ProductPro+" tok"] = ErrUnavailable

	status, got := f.verify(t, purchases(ProductPro, "tok"))

	if status != 200 || got.Tier != "Pro" || got.Purchases[0].Acknowledged {
		t.Errorf("%d %+v", status, got)
	}
}

func TestVerify_UserAndStoreFailures(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.play.subs["tok"] = activeSub(ProductPro, "monthly")
	if rec := serve(f.mux, "nobody", purchases(ProductPro, "tok")); rec.Code != 404 || !strings.Contains(rec.Body.String(), `"user_not_found"`) {
		t.Errorf("unknown user: %d %s", rec.Code, rec.Body.String())
	}
	if len(f.play.calls) != 0 {
		t.Errorf("calls = %v", f.play.calls)
	}

	f.ledger.err = errors.New("database down")
	if rec := serve(f.mux, userID, purchases(ProductPro, "tok")); rec.Code != 500 {
		t.Errorf("database failure: %d", rec.Code)
	}
}

func TestVerify_Off(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	Routes(mux, nil, slog.New(slog.DiscardHandler))

	rec := serve(mux, userID, purchases(ProductPro, "tok"))

	if rec.Code != 503 || !strings.Contains(rec.Body.String(), `"error":"billing_unavailable"`) {
		t.Errorf("%d %s", rec.Code, rec.Body.String())
	}
}
