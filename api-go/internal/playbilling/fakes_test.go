package playbilling

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

var testNow = time.Date(2026, 12, 29, 12, 30, 0, 0, time.UTC)

const (
	userID    = "u1"
	otherID   = "u2"
	userToken = "11111111-1111-4111-8111-111111111111"
	othersID  = "22222222-2222-4222-8222-222222222222"
)

type fakePlay struct {
	mu       sync.Mutex
	calls    []string
	subs     map[string]Subscription
	products map[string]ProductPurchase
	failOn   map[string]error
	// during runs once inside the next subscription fetch, after its state is
	// read, to model another apply overtaking it.
	during func()
	// voided holds the list's pages by page token.
	voided map[string]VoidedPage
}

func (f *fakePlay) VoidedPurchases(_ context.Context, pageToken string) (VoidedPage, error) {
	if err := f.log("voided %s", pageToken); err != nil {
		return VoidedPage{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.voided[pageToken], nil
}

func (f *fakePlay) log(format string, args ...any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	call := fmt.Sprintf(format, args...)
	f.calls = append(f.calls, call)
	return f.failOn[call]
}

func (f *fakePlay) Subscription(_ context.Context, token string) (Subscription, error) {
	if err := f.log("get %s", token); err != nil {
		return Subscription{}, err
	}
	f.mu.Lock()
	s, ok := f.subs[token]
	during := f.during
	f.during = nil
	f.mu.Unlock()
	if during != nil {
		during()
	}
	if !ok {
		return Subscription{}, ErrMissing
	}
	return s, nil
}

func (f *fakePlay) Product(_ context.Context, token string) (ProductPurchase, error) {
	if err := f.log("product %s", token); err != nil {
		return ProductPurchase{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.products[token]
	if !ok {
		return ProductPurchase{}, ErrMissing
	}
	return p, nil
}

func (f *fakePlay) AcknowledgeSubscription(_ context.Context, productID, token string) error {
	if err := f.log("ack %s %s", productID, token); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.subs[token]
	s.AckPending = false
	f.subs[token] = s
	return nil
}

func (f *fakePlay) AcknowledgeProduct(_ context.Context, productID, token string) error {
	if err := f.log("ack %s %s", productID, token); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	p := f.products[token]
	p.AckPending = false
	f.products[token] = p
	return nil
}

func (f *fakePlay) CancelSubscription(_ context.Context, token string, how CancellationType) error {
	if err := f.log("cancel %s %s", token, how); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.subs[token]
	s.State = stateCanceled
	s.Items = slices.Clone(s.Items)
	for i := range s.Items {
		s.Items[i].AutoRenew = false
	}
	f.subs[token] = s
	return nil
}

func (f *fakePlay) did(prefix string) []string {
	var out []string
	for _, c := range f.calls {
		if strings.HasPrefix(c, prefix) {
			out = append(out, c)
		}
	}
	return out
}

// fakeLedger keeps the rules playbilling relies on: unique event ids, grants
// that never change user, MustOwn and the stale guard.
type fakeLedger struct {
	grants []entitlements.Grant
	events []entitlements.Event
	writes []string
	err    error
	// claimed runs once before the next write, to model a concurrent owner.
	claimed    func()
	due        []entitlements.Grant
	dueWindow  time.Duration
	dueErr     error
	candidates []string
}

func (f *fakeLedger) GoogleDueForReconcile(_ context.Context, window time.Duration) ([]entitlements.Grant, error) {
	f.dueWindow = window
	return f.due, f.dueErr
}

func (f *fakeLedger) GoogleOverlapCandidates(context.Context) ([]string, error) {
	return f.candidates, f.err
}

func (f *fakeLedger) append(e entitlements.Event) entitlements.Outcome {
	if e.ExternalEventID != "" && slices.ContainsFunc(f.events, func(have entitlements.Event) bool {
		return have.Source == e.Source && have.ExternalEventID == e.ExternalEventID
	}) {
		return entitlements.OutcomeDuplicate
	}
	f.events = append(f.events, e)
	return e.Outcome
}

func (f *fakeLedger) userGrants(userID string) []entitlements.Grant {
	var out []entitlements.Grant
	for _, g := range f.grants {
		if g.UserID == userID {
			out = append(out, g)
		}
	}
	return out
}

func (f *fakeLedger) Write(_ context.Context, userID string, build entitlements.Builder) (entitlements.WriteResult, error) {
	if f.err != nil {
		return entitlements.WriteResult{}, f.err
	}
	if f.claimed != nil {
		f.claimed()
		f.claimed = nil
	}
	f.writes = append(f.writes, userID)
	before := entitlements.Project(entitlements.Cache{}, f.userGrants(userID), testNow)
	changes, err := build(before, f.userGrants(userID))
	if err != nil {
		return entitlements.WriteResult{}, err
	}
	res := entitlements.WriteResult{Before: before}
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
			if c.MustOwn {
				return entitlements.WriteResult{}, entitlements.ErrGrantOwnedByOther
			}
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
		e.UserID, e.Outcome, e.GrantExternalID = userID, outcome, c.ExternalID
		f.append(e)
		res.Outcomes = append(res.Outcomes, outcome)
	}
	res.After = entitlements.Project(before, f.userGrants(userID), testNow)
	res.Grants = f.userGrants(userID)
	return res, nil
}

func (f *fakeLedger) Record(_ context.Context, e entitlements.Event) (entitlements.Outcome, error) {
	return f.append(e), f.err
}

func (f *fakeLedger) Note(_ context.Context, userID string, e entitlements.Event) (entitlements.Outcome, error) {
	e.UserID = userID
	return f.append(e), f.err
}

func (f *fakeLedger) Grants(_ context.Context, userID string) ([]entitlements.Grant, error) {
	return f.userGrants(userID), f.err
}

func (f *fakeLedger) Owner(_ context.Context, externalID string, sources ...entitlements.Source) (string, error) {
	for _, g := range f.grants {
		if g.ExternalID == externalID && slices.Contains(sources, g.Source) {
			return g.UserID, f.err
		}
	}
	return "", cmp.Or(f.err, entitlements.ErrGrantNotFound)
}

func (f *fakeLedger) grant(externalID string) entitlements.Grant {
	for _, g := range f.grants {
		if g.ExternalID == externalID {
			return g
		}
	}
	return entitlements.Grant{}
}

type fakeUsers struct {
	profiles map[string]*profiles.UserProfile
	ledger   *fakeLedger
	err      error
}

func (f *fakeUsers) Get(_ context.Context, id string) (*profiles.UserProfile, error) {
	p, ok := f.profiles[id]
	if f.err != nil {
		return nil, f.err
	}
	if !ok {
		return nil, profiles.ErrNotFound
	}
	copied := *p
	if grants := f.ledger.userGrants(id); len(grants) > 0 {
		copied.ApplyLedger(entitlements.Project(entitlements.Cache{}, grants, testNow))
	}
	return &copied, nil
}

func (f *fakeUsers) GetByAppAccountToken(ctx context.Context, token string) (*profiles.UserProfile, error) {
	for id, p := range f.profiles {
		if p.AppAccountToken != nil && *p.AppAccountToken == token {
			return f.Get(ctx, id)
		}
	}
	return nil, profiles.ErrNotFound
}

type fakeAuth0 struct {
	mu     sync.Mutex
	synced []string
	err    error
}

func (f *fakeAuth0) UpdateSubscriptionTier(_ context.Context, userID, tier string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.synced = append(f.synced, userID+" "+tier)
	return f.err
}

type fakeNotifier struct {
	mu      sync.Mutex
	alerts  []subscriptionevents.AlertKind
	changes []string
}

func (f *fakeNotifier) Changed(_ context.Context, before, after subscriptionevents.Snapshot, source subscriptionevents.Source) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if typ, ok := subscriptionevents.Classify(before, after); ok {
		f.changes = append(f.changes, string(source)+" "+string(typ)+" "+string(after.Plan))
	}
}

func (f *fakeNotifier) Alert(_ context.Context, kind subscriptionevents.AlertKind, _ subscriptionevents.Source) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.alerts = append(f.alerts, kind)
}

type fakeWeb struct {
	settled []string
	err     error
}

func (f *fakeWeb) SettleOverlap(_ context.Context, userID string) error {
	f.settled = append(f.settled, userID)
	return f.err
}

type fixture struct {
	play   *fakePlay
	ledger *fakeLedger
	users  *fakeUsers
	auth0  *fakeAuth0
	notify *fakeNotifier
	web    *fakeWeb
	svc    *Service
	mux    *http.ServeMux
}

func testProfile(t *testing.T, id, accountToken string) *profiles.UserProfile {
	t.Helper()
	p, err := profiles.NewProfile(id, id+"@example.com", testNow)
	if err != nil {
		t.Fatal(err)
	}
	p.AppAccountToken = &accountToken
	return p
}

func newFixture(t *testing.T, cfg ...Config) *fixture {
	t.Helper()
	f := &fixture{
		play:   &fakePlay{subs: map[string]Subscription{}, products: map[string]ProductPurchase{}, failOn: map[string]error{}},
		ledger: &fakeLedger{},
		auth0:  &fakeAuth0{},
		notify: &fakeNotifier{},
		web:    &fakeWeb{},
	}
	f.users = &fakeUsers{ledger: f.ledger, profiles: map[string]*profiles.UserProfile{
		userID:  testProfile(t, userID, userToken),
		otherID: testProfile(t, otherID, othersID),
	}}
	var c Config
	if len(cfg) > 0 {
		c = cfg[0]
	}
	f.svc = NewService(f.play, f.ledger, f.users, f.users, f.auth0, f.notify, f.web, c,
		func() time.Time { return testNow }, slog.New(slog.DiscardHandler))
	f.mux = http.NewServeMux()
	Routes(f.mux, f.svc, slog.New(slog.DiscardHandler))
	return f
}

func serve(mux *http.ServeMux, subject, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(auth.WithSubject(context.Background(), subject),
		http.MethodPost, "/v1/subscriptions/verify-play", strings.NewReader(body))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func activeSub(productID, basePlan string) Subscription {
	return Subscription{
		State: stateActive, AckPending: true, AccountID: userToken, StartTime: testNow.AddDate(0, 0, -1),
		Items: []LineItem{{ProductID: productID, BasePlanID: basePlan, ExpiryTime: testNow.AddDate(0, 1, 0), AutoRenew: true}},
	}
}

func boughtLifetime() ProductPurchase {
	return ProductPurchase{
		State: purchasePurchased, AckPending: true, AccountID: userToken,
		CompletedAt: testNow.AddDate(0, 0, -1), ProductIDs: []string{ProductLifetime},
	}
}
