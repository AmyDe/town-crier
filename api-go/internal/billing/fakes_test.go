package billing

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v87/webhook"

	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

var testNow = time.Date(2026, 12, 23, 12, 30, 0, 0, time.UTC)

const (
	testSecret = "whsec_test"
	userID     = "u1"
)

type fakeStripe struct {
	calls           []string
	customerKeys    []string
	sessionKeys     []string
	sessions        []SessionParams
	session         CheckoutSession
	subs            map[string]Subscription
	payments        map[string][]string
	disputeCustomer string
	charges         map[string]fakeCharge
	missingCustomer string
	invoices        map[string]Invoice
	scheduled       map[string]ScheduledPrice
	refunded        map[string]int64
	refundKeys      map[string]int64
	failOn          map[string]error
	err             error
}

func (f *fakeStripe) log(format string, args ...any) {
	f.calls = append(f.calls, fmt.Sprintf(format, args...))
}

func (f *fakeStripe) CreateCustomer(_ context.Context, userID, email, key string) (string, error) {
	f.log("customer %s %s", userID, email)
	f.customerKeys = append(f.customerKeys, key)
	return fmt.Sprintf("cus_new%d", len(f.customerKeys)), f.err
}

func (f *fakeStripe) CreateCheckoutSession(_ context.Context, p SessionParams, key string) (string, string, error) {
	if p.CustomerID == f.missingCustomer && f.missingCustomer != "" {
		return "", "", ErrCustomerMissing
	}
	f.sessions = append(f.sessions, p)
	f.sessionKeys = append(f.sessionKeys, key)
	return "cs_" + p.Plan, "https://checkout.example/" + p.Plan, f.err
}

func (f *fakeStripe) CreatePortalSession(_ context.Context, customerID, returnURL string) (string, error) {
	f.log("portal %s %s", customerID, returnURL)
	return "https://portal.example", f.err
}

func (f *fakeStripe) CheckoutSession(_ context.Context, id string) (CheckoutSession, error) {
	f.log("fetch session %s", id)
	return f.session, f.err
}

func (f *fakeStripe) Subscription(_ context.Context, id string) (Subscription, error) {
	f.log("fetch subscription %s", id)
	sub, ok := f.subs[id]
	if !ok {
		return Subscription{}, ErrMissing
	}
	if err := f.failOn["subscription "+id]; err != nil {
		return Subscription{}, err
	}
	return sub, f.err
}

func (f *fakeStripe) ScheduledPrice(_ context.Context, id string) (ScheduledPrice, error) {
	f.log("fetch schedule %s", id)
	return f.scheduled[id], f.failOn["schedule"]
}

func (f *fakeStripe) CustomerSubscriptions(_ context.Context, customerID string) ([]Subscription, error) {
	var out []Subscription
	for _, s := range f.subs {
		if s.CustomerID == customerID {
			out = append(out, s)
		}
	}
	slices.SortFunc(out, func(a, b Subscription) int { return strings.Compare(a.ID, b.ID) })
	return out, f.err
}

func (f *fakeStripe) CancelSubscription(ctx context.Context, id string) error {
	return f.CancelWithComment(ctx, id, "")
}

func (f *fakeStripe) CancelWithComment(_ context.Context, id, comment string) error {
	f.log("cancel %s", id)
	if err := f.failOn["cancel"]; err != nil {
		return err
	}
	if sub, ok := f.subs[id]; ok && sub.Status != "canceled" {
		sub.Status, sub.CancelComment, sub.EndedAt = "canceled", comment, testNow
		f.subs[id] = sub
	}
	return f.err
}

func (f *fakeStripe) Invoice(_ context.Context, id string) (Invoice, error) {
	inv, ok := f.invoices[id]
	if !ok {
		return Invoice{}, ErrMissing
	}
	return inv, f.failOn["invoice"]
}

func (f *fakeStripe) RefundedPence(_ context.Context, pi string) (int64, error) {
	return f.refunded[pi], f.err
}

func (f *fakeStripe) DeleteCustomer(_ context.Context, id string) error {
	f.log("delete customer %s", id)
	return f.failOn["delete"]
}

func (f *fakeStripe) PaidPaymentIntents(_ context.Context, invoiceID string) ([]string, error) {
	return f.payments[invoiceID], f.err
}

func (f *fakeStripe) Refund(_ context.Context, pi string, amount int64, key string) error {
	if key == "" {
		return errors.New("no idempotency key")
	}
	f.log("refund %s %d", pi, amount)
	if err := f.failOn["refund"]; err != nil {
		return err
	}
	if sent, ok := f.refundKeys[key]; ok {
		if sent != amount {
			return errors.New("idempotency key reused with another amount")
		}
		return nil
	}
	if f.refundKeys == nil {
		f.refundKeys, f.refunded = map[string]int64{}, map[string]int64{}
	}
	f.refundKeys[key] = amount
	f.refunded[pi] += amount
	return f.err
}

func (f *fakeStripe) DisputeCustomer(_ context.Context, id string) (string, error) {
	f.log("fetch dispute %s", id)
	return f.disputeCustomer, f.err
}

type fakeCharge struct {
	paymentIntentID string
	refundedInFull  bool
}

func (f *fakeStripe) ChargeRefund(_ context.Context, id string) (string, bool, error) {
	f.log("fetch charge %s", id)
	c, ok := f.charges[id]
	if !ok {
		return "", false, ErrMissing
	}
	return c.paymentIntentID, c.refundedInFull, f.err
}

func (f *fakeStripe) did(prefix string) []string {
	var out []string
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			out = append(out, c)
		}
	}
	return out
}

// fakeLedger keeps the rules billing relies on: unique event ids, grants that
// never change user, and the stale guard.
type fakeLedger struct {
	grants []entitlements.Grant
	events []entitlements.Event
	cache  entitlements.Cache
	err    error
}

func (f *fakeLedger) append(e entitlements.Event) entitlements.Outcome {
	if e.ExternalEventID != "" {
		for _, have := range f.events {
			if have.Source == e.Source && have.ExternalEventID == e.ExternalEventID {
				return entitlements.OutcomeDuplicate
			}
		}
	}
	if e.OccurredAt.IsZero() {
		e.OccurredAt = testNow
	}
	f.events = append(f.events, e)
	return e.Outcome
}

func (f *fakeLedger) Write(_ context.Context, userID string, build entitlements.Builder) (entitlements.WriteResult, error) {
	if f.err != nil {
		return entitlements.WriteResult{}, f.err
	}
	changes, err := build(f.cache, slices.Clone(f.grants))
	if err != nil {
		return entitlements.WriteResult{}, err
	}
	res := entitlements.WriteResult{Before: f.cache}
	for _, c := range changes {
		i := slices.IndexFunc(f.grants, func(g entitlements.Grant) bool {
			return g.Source == c.Source && g.ExternalID == c.ExternalID
		})
		var existing *entitlements.Grant
		if i >= 0 {
			copied := f.grants[i]
			existing = &copied
		}
		outcome := entitlements.OutcomeApplied
		switch {
		case existing != nil && existing.UserID != userID:
			outcome = entitlements.OutcomeRejected
		case existing != nil && c.EventAt.Before(existing.LastEventAt):
			outcome = entitlements.OutcomeIgnoredStale
		default:
			if g := c.Mutate(existing); g != nil {
				stored := *g
				stored.UserID, stored.Source, stored.ExternalID, stored.LastEventAt = userID, c.Source, c.ExternalID, c.EventAt
				if i >= 0 {
					stored.ID, stored.HadTrial = f.grants[i].ID, stored.HadTrial || f.grants[i].HadTrial
					f.grants[i] = stored
				} else {
					stored.ID = int64(len(f.grants) + 1)
					f.grants = append(f.grants, stored)
				}
			}
		}
		e := c.Event
		e.Outcome, e.GrantExternalID = outcome, c.ExternalID
		f.append(e)
		res.Outcomes = append(res.Outcomes, outcome)
	}
	f.cache = entitlements.Project(f.cache, f.grants, testNow)
	res.After, res.Grants = f.cache, slices.Clone(f.grants)
	return res, nil
}

func (f *fakeLedger) Record(_ context.Context, e entitlements.Event) (entitlements.Outcome, error) {
	switch e.Outcome {
	case entitlements.OutcomeNoUser, entitlements.OutcomeRejected, entitlements.OutcomeIgnored:
		return f.append(e), f.err
	default:
		return "", fmt.Errorf("cannot record %q without a user", e.Outcome)
	}
}

func (f *fakeLedger) Note(_ context.Context, userID string, e entitlements.Event) (entitlements.Outcome, error) {
	e.UserID = userID
	return f.append(e), f.err
}

func (f *fakeLedger) Seen(_ context.Context, source entitlements.EventSource, id string) (bool, error) {
	return slices.ContainsFunc(f.events, func(e entitlements.Event) bool {
		return e.Source == source && e.ExternalEventID == id
	}), f.err
}

func (f *fakeLedger) Owner(_ context.Context, externalID string, sources ...entitlements.Source) (string, error) {
	for _, g := range f.grants {
		if g.ExternalID == externalID && slices.Contains(sources, g.Source) {
			return g.UserID, f.err
		}
	}
	return "", cmp.Or(f.err, entitlements.ErrGrantNotFound)
}

func (f *fakeLedger) Grants(context.Context, string) ([]entitlements.Grant, error) {
	return slices.Clone(f.grants), f.err
}

func (f *fakeLedger) Events(context.Context, string) ([]entitlements.Event, error) {
	return slices.Clone(f.events), f.err
}

func (f *fakeLedger) StripeDueForReconcile(_ context.Context, window time.Duration) ([]entitlements.Grant, error) {
	var out []entitlements.Grant
	for _, g := range f.grants {
		live := g.Status == entitlements.StatusActive || g.Status == entitlements.StatusGrace
		if g.Source == entitlements.SourceStripe && live && g.PeriodEnd != nil && !g.PeriodEnd.After(testNow.Add(window)) {
			out = append(out, g)
		}
	}
	return out, f.err
}

func (f *fakeLedger) StripeOverlapCandidates(context.Context) ([]string, error) {
	var out []string
	for _, g := range f.grants {
		if g.Source == entitlements.SourceStripe && !slices.Contains(out, g.UserID) {
			out = append(out, g.UserID)
		}
	}
	return out, f.err
}

func (f *fakeLedger) grant(externalID string) entitlements.Grant {
	for _, g := range f.grants {
		if g.ExternalID == externalID {
			return g
		}
	}
	return entitlements.Grant{}
}

type fakeUsers struct{ profile *profiles.UserProfile }

func (f *fakeUsers) Get(_ context.Context, id string) (*profiles.UserProfile, error) {
	if f.profile == nil || f.profile.UserID != id {
		return nil, profiles.ErrNotFound
	}
	copied := *f.profile
	return &copied, nil
}

func (f *fakeUsers) SetStripeCustomerID(_ context.Context, _ string, _ *string, id string) (string, error) {
	f.profile.StripeCustomerID = &id
	return id, nil
}

func (f *fakeUsers) UserIDByStripeCustomerID(_ context.Context, id string) (string, error) {
	if f.profile == nil || f.profile.StripeCustomerID == nil || *f.profile.StripeCustomerID != id {
		return "", profiles.ErrNotFound
	}
	return f.profile.UserID, nil
}

type fakeAuth0 struct {
	tiers []string
	err   error
}

func (f *fakeAuth0) UpdateSubscriptionTier(_ context.Context, _, tier string) error {
	f.tiers = append(f.tiers, tier)
	return f.err
}

type fakeNotifier struct {
	alerts  []subscriptionevents.AlertKind
	changes []string
}

func (f *fakeNotifier) Changed(_ context.Context, before, after subscriptionevents.Snapshot, _ subscriptionevents.Source) {
	if typ, ok := subscriptionevents.Classify(before, after); ok {
		f.changes = append(f.changes, string(typ)+" "+string(after.Plan))
	}
}

func (f *fakeNotifier) Alert(_ context.Context, kind subscriptionevents.AlertKind, _ subscriptionevents.Source) {
	f.alerts = append(f.alerts, kind)
}

type fixture struct {
	stripe *fakeStripe
	ledger *fakeLedger
	users  *fakeUsers
	auth0  *fakeAuth0
	notify *fakeNotifier
	svc    *Service
	mux    *http.ServeMux
}

var testPrices = Prices{PersonalMonthly: "price_p", ProMonthly: "price_m", ProAnnual: "price_a", ProLifetime: "price_l"}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	p, err := profiles.NewProfile(userID, "a@example.com", testNow)
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{
		stripe: &fakeStripe{subs: map[string]Subscription{}, payments: map[string][]string{}},
		ledger: &fakeLedger{},
		users:  &fakeUsers{profile: p},
		auth0:  &fakeAuth0{},
		notify: &fakeNotifier{},
	}
	f.svc = NewService(f.stripe, f.ledger, f.users, f.auth0, f.notify,
		Config{Prices: testPrices, WebhookSecret: testSecret, WebBaseURL: "https://web.example"},
		func() time.Time { return testNow }, slog.New(slog.DiscardHandler))
	f.mux = http.NewServeMux()
	Routes(f.mux, f.svc, slog.New(slog.DiscardHandler))
	return f
}

func serve(mux *http.ServeMux, method, path, body string, header http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(auth.WithSubject(context.Background(), userID), method, path, strings.NewReader(body))
	for k, v := range header {
		req.Header[k] = v
	}
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

// deliver posts a correctly signed event whose payload object carries nothing
// but its id, so any state applied must have been fetched.
func (f *fixture) deliver(t *testing.T, eventID, eventType, objectID string) int {
	t.Helper()
	payload := fmt.Sprintf(`{"id":%q,"object":"event","api_version":"2020-01-01","type":%q,"data":{"object":{"id":%q,"status":"payload-status"}}}`,
		eventID, eventType, objectID)
	signed := webhook.GenerateTestSignedPayload(&webhook.UnsignedPayload{Payload: []byte(payload), Secret: testSecret})
	rec := serve(f.mux, http.MethodPost, "/v1/webhooks/stripe", payload, http.Header{"Stripe-Signature": {signed.Header}})
	return rec.Code
}

func sub(id, price, status string) Subscription {
	return Subscription{
		ID: id, CustomerID: "cus_1", UserID: userID, Status: status, PriceID: price, LatestInvoiceID: "in_" + id,
		CurrentPeriodStart: testNow.AddDate(0, 0, -1), CurrentPeriodEnd: testNow.AddDate(0, 1, -1),
		Created: testNow.AddDate(0, 0, -1),
	}
}
