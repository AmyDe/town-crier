//go:build integration

package playbilling

import (
	"context"
	"log/slog"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AmyDe/town-crier/api-go/internal/billing"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

// watchedLedger can check after every commit that no user holds two live Google
// subscription grants.
type watchedLedger struct {
	*entitlements.Service
	t           *testing.T
	oneLivePlan bool
}

func (w *watchedLedger) Write(ctx context.Context, userID string, build entitlements.Builder) (entitlements.WriteResult, error) {
	res, err := w.Service.Write(ctx, userID, build)
	live := 0
	for _, g := range res.Grants {
		if g.Source == entitlements.SourceGoogle && (g.Status == entitlements.StatusActive || g.Status == entitlements.StatusGrace) {
			live++
		}
	}
	if w.oneLivePlan && live > 1 {
		w.t.Errorf("%d live google grants after a commit", live)
	}
	return res, err
}

type flow struct {
	*fixture
	pool   *pgxpool.Pool
	ledger *entitlements.Service
	store  *profiles.PostgresStore
	// accounts maps a user to the app account token the database gave them.
	accounts map[string]string
	clock    time.Time
	watched  *watchedLedger
	mu       sync.Mutex
}

func newFlow(t *testing.T) *flow {
	t.Helper()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users", "subscription_grants", "subscription_events")
	ctx := context.Background()
	f := &flow{fixture: newFixture(t), pool: pool, store: profiles.NewPostgresStore(pool), clock: testNow}
	f.accounts = map[string]string{}
	for _, id := range []string{userID, otherID} {
		p, err := profiles.NewProfile(id, id+"@example.com", testNow)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.store.Save(ctx, p); err != nil {
			t.Fatal(err)
		}
		saved, err := f.store.Get(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		f.accounts[id] = *saved.AppAccountToken
	}
	logger := slog.New(slog.DiscardHandler)
	now := func() time.Time {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.clock
	}
	f.ledger = entitlements.NewService(pool, logger, now)
	f.watched = &watchedLedger{Service: f.ledger, t: t}
	f.svc = NewService(f.play, f.watched, f.store, profiles.NewPostgresAdminStore(pool),
		f.auth0, f.notify, nil, Config{}, now, logger)
	f.mux = http.NewServeMux()
	Routes(f.mux, f.svc, logger)
	return f
}

func (f *flow) accountID(id string) string { return f.accounts[id] }

func (f *flow) advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.clock = f.clock.Add(d)
}

func (f *flow) sub(owner, productID, basePlan string) Subscription {
	s := activeSub(productID, basePlan)
	s.AccountID = f.accountID(owner)
	return s
}

func (f *flow) grant(t *testing.T, source entitlements.Source, externalID string) (status, reason string, autoRenew bool) {
	t.Helper()
	err := f.pool.QueryRow(context.Background(), `SELECT status, COALESCE(revoke_reason, ''), auto_renew
FROM subscription_grants WHERE source = $1 AND external_id = $2`, string(source), externalID).Scan(&status, &reason, &autoRenew)
	if err != nil {
		t.Fatal(err)
	}
	return status, reason, autoRenew
}

func (f *flow) tier(t *testing.T, id string) string {
	t.Helper()
	p, err := f.store.Get(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return p.EffectiveTier(f.svc.now()).String()
}

func (f *flow) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *flow) seed(t *testing.T, source entitlements.Source, externalID string) {
	t.Helper()
	g := seedGrant(userID, externalID, source)
	_, err := f.ledger.Write(context.Background(), userID, func(entitlements.Cache, []entitlements.Grant) ([]entitlements.Change, error) {
		return []entitlements.Change{{
			Source: source, ExternalID: externalID, EventAt: f.clock,
			Mutate: func(*entitlements.Grant) *entitlements.Grant { return &g },
			Event:  entitlements.Event{Source: entitlements.EventSourceAdmin, EventType: "seed"},
		}}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestPlayFlow_BuyToExpiry(t *testing.T) {
	f := newFlow(t)
	f.watched.oneLivePlan = true
	s := f.sub(userID, ProductPro, "monthly")
	s.Items[0].FreeTrial = true
	for _, step := range []struct {
		name      string
		edit      func(*Subscription)
		status    string
		autoRenew bool
		tier      string
	}{
		{"buy", func(*Subscription) {}, "active", true, "Pro"},
		{"duplicate", func(*Subscription) {}, "active", true, "Pro"},
		{"renew", func(s *Subscription) {
			s.Items[0].FreeTrial = false
			s.Items[0].ExpiryTime = testNow.AddDate(0, 2, 0)
		}, "active", true, "Pro"},
		{"grace", func(s *Subscription) { s.State = stateGrace }, "grace", true, "Pro"},
		{"hold", func(s *Subscription) {
			s.State, s.Items[0].ExpiryTime = stateOnHold, testNow.Add(-time.Hour)
		}, "expired", true, "Free"},
		{"recover", func(s *Subscription) {
			s.State, s.Items[0].ExpiryTime = stateActive, testNow.AddDate(0, 1, 0)
		}, "active", true, "Pro"},
		{"cancel", func(s *Subscription) {
			s.State, s.Items[0].AutoRenew = stateCanceled, false
		}, "active", false, "Pro"},
		{"expire", func(s *Subscription) {
			s.State, s.Items[0].ExpiryTime = stateExpired, testNow.Add(-time.Minute)
		}, "expired", false, "Free"},
	} {
		f.advance(time.Minute)
		step.edit(&s)
		f.play.subs["tok"] = s
		s.AckPending = false

		status, got := f.verify(t, purchases(ProductPro, "tok"))

		if status != http.StatusOK || got.Tier != step.tier || f.tier(t, userID) != step.tier {
			t.Fatalf("%s: %d %+v", step.name, status, got)
		}
		if st, _, renew := f.grant(t, entitlements.SourceGoogle, "tok"); st != step.status || renew != step.autoRenew {
			t.Fatalf("%s: grant = %s, renew %v", step.name, st, renew)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM subscription_grants WHERE had_trial AND product_id = 'play_pro_monthly'`); n != 1 {
		t.Errorf("had_trial grants = %d", n)
	}
	if acks := f.play.did("ack"); len(acks) != 1 {
		t.Errorf("acks = %v", acks)
	}
}

func TestPlayFlow_Upgrade(t *testing.T) {
	f := newFlow(t)
	f.watched.oneLivePlan = true
	f.play.subs["personal"] = f.sub(userID, ProductPersonal, "monthly")
	f.apply(t, "personal", verifyOrigin)

	upgrade := f.sub(userID, ProductPro, "monthly")
	upgrade.State, upgrade.LinkedToken = statePending, "personal"
	f.play.subs["pro"] = upgrade
	f.advance(time.Minute)
	f.apply(t, "pro", verifyOrigin)
	if st, _, renew := f.grant(t, entitlements.SourceGoogle, "personal"); st != "active" || !renew || f.tier(t, userID) != "Personal" {
		t.Fatalf("pending upgrade: %s %v %s", st, renew, f.tier(t, userID))
	}

	upgrade.State = stateActive
	f.play.subs["pro"] = upgrade
	f.advance(time.Minute)
	f.apply(t, "pro", verifyOrigin)
	if st, _, renew := f.grant(t, entitlements.SourceGoogle, "personal"); st != "expired" || renew || f.tier(t, userID) != "Pro" {
		t.Fatalf("upgrade: %s %v %s", st, renew, f.tier(t, userID))
	}
}

func TestPlayFlow_UpgradeFromAnotherAccount(t *testing.T) {
	f := newFlow(t)
	f.watched.oneLivePlan = true
	f.play.subs["old"] = f.sub(otherID, ProductPersonal, "monthly")
	if _, err := f.svc.ApplySubscription(context.Background(), "old", verifyOrigin, otherID); err != nil {
		t.Fatal(err)
	}
	s := f.sub(userID, ProductPro, "monthly")
	s.LinkedToken = "old"
	f.play.subs["new"] = s
	f.advance(time.Minute)

	f.apply(t, "new", verifyOrigin)

	if st, _, _ := f.grant(t, entitlements.SourceGoogle, "old"); st != "expired" || f.tier(t, otherID) != "Free" || f.tier(t, userID) != "Pro" {
		t.Errorf("old = %s, tiers = %s %s", st, f.tier(t, userID), f.tier(t, otherID))
	}
}

func TestPlayFlow_StaleFetchLoses(t *testing.T) {
	f := newFlow(t)
	s := f.sub(userID, ProductPro, "monthly")
	f.play.subs["tok"] = s
	f.apply(t, "tok", verifyOrigin)
	f.advance(time.Minute)
	f.play.during = func() {
		f.advance(time.Second)
		over := s
		over.State, over.Items = stateExpired, []LineItem{{ProductID: ProductPro, BasePlanID: "monthly", ExpiryTime: testNow}}
		f.play.mu.Lock()
		f.play.subs["tok"] = over
		f.play.mu.Unlock()
		f.apply(t, "tok", verifyOrigin)
	}

	got := f.apply(t, "tok", verifyOrigin)

	if got.Outcome != entitlements.OutcomeIgnoredStale || got.State != StateInactive {
		t.Errorf("applied = %+v", got)
	}
	if st, _, _ := f.grant(t, entitlements.SourceGoogle, "tok"); st != "expired" || f.tier(t, userID) != "Free" {
		t.Errorf("grant = %s, tier = %s", st, f.tier(t, userID))
	}
}

func TestPlayFlow_ConcurrentApplies(t *testing.T) {
	f := newFlow(t)
	f.play.subs["tok"] = f.sub(userID, ProductPro, "monthly")

	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			if _, err := f.svc.ApplySubscription(context.Background(), "tok", verifyOrigin, userID); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()

	if n := f.count(t, `SELECT count(*) FROM subscription_grants WHERE user_id = $1 AND status = 'active'`, userID); n != 1 {
		t.Errorf("grants = %d", n)
	}
	if f.tier(t, userID) != "Pro" || len(f.play.did("ack")) == 0 {
		t.Errorf("tier = %s, calls = %v", f.tier(t, userID), f.play.calls)
	}
}

func TestPlayFlow_ClaimedByAnotherUser(t *testing.T) {
	f := newFlow(t)
	f.play.subs["tok"] = f.sub(otherID, ProductPro, "monthly")

	status, got := f.verify(t, purchases(ProductPro, "tok"))

	if status != http.StatusConflict || got.Error != "transaction_already_claimed" {
		t.Fatalf("%d %+v", status, got)
	}
	if f.tier(t, userID) != "Free" || f.tier(t, otherID) != "Pro" || len(f.play.did("ack")) != 1 {
		t.Errorf("tiers = %s %s, calls = %v", f.tier(t, userID), f.tier(t, otherID), f.play.calls)
	}
}

func TestPlayFlow_NobodyOwnsIt(t *testing.T) {
	f := newFlow(t)
	s := activeSub(ProductPro, "monthly")
	s.AccountID = "not-a-uuid"
	f.play.subs["tok"] = s

	for range 2 {
		got, err := f.svc.ApplySubscription(context.Background(), "tok", verifyOrigin, "")
		if err != nil || got.Outcome != entitlements.OutcomeNoUser {
			t.Fatalf("%+v, %v", got, err)
		}
	}

	if n := f.count(t, `SELECT count(*) FROM subscription_events WHERE outcome = 'no_user'`); n != 1 {
		t.Errorf("events = %d", n)
	}
	if len(f.notify.alerts) != 1 || len(f.play.did("ack")) != 0 {
		t.Errorf("alerts = %v, calls = %v", f.notify.alerts, f.play.calls)
	}
}

func TestPlayFlow_AppleAndGoogleAreIndependent(t *testing.T) {
	f := newFlow(t)
	f.seed(t, entitlements.SourceApple, "apple-1")
	f.play.subs["tok"] = f.sub(userID, ProductPro, "monthly")
	f.advance(time.Minute)
	f.apply(t, "tok", verifyOrigin)
	if !slices.Equal(f.notify.alerts, []subscriptionevents.AlertKind{subscriptionevents.AlertStoreOverlap}) {
		t.Fatalf("alerts = %v", f.notify.alerts)
	}

	over := f.sub(userID, ProductPro, "monthly")
	over.State, over.Items[0].ExpiryTime = stateExpired, testNow.Add(-time.Hour)
	f.play.subs["tok"] = over
	f.advance(time.Minute)
	origin := verifyOrigin
	origin.Revoked = entitlements.RevokeRevoke
	f.apply(t, "tok", origin)

	if st, reason, _ := f.grant(t, entitlements.SourceGoogle, "tok"); st != "revoked" || reason != "revoke" {
		t.Errorf("google = %s %s", st, reason)
	}
	if st, _, _ := f.grant(t, entitlements.SourceApple, "apple-1"); st != "active" || f.tier(t, userID) != "Pro" {
		t.Errorf("apple = %s, tier = %s", st, f.tier(t, userID))
	}
}

func TestPlayFlow_LifetimeStopsTheUsersRenewal(t *testing.T) {
	f := newFlow(t)
	f.play.subs["sub"] = f.sub(userID, ProductPro, "monthly")
	f.apply(t, "sub", verifyOrigin)
	p := boughtLifetime()
	p.AccountID = f.accountID(userID)
	f.play.products["life"] = p
	f.advance(time.Minute)

	f.applyLifetime(t, "life", verifyOrigin)

	if st, _, renew := f.grant(t, entitlements.SourceGoogle, "sub"); st != "active" || renew || f.tier(t, userID) != "Pro" {
		t.Errorf("subscription = %s %v", st, renew)
	}
	if got := f.play.did("cancel"); len(got) != 1 {
		t.Errorf("cancels = %v", got)
	}
}

// webStripe is the part of Stripe an overlap cancellation uses.
type webStripe struct {
	sub       billing.Subscription
	cancelled int
	refunded  int64
}

func (w *webStripe) Subscription(context.Context, string) (billing.Subscription, error) {
	return w.sub, nil
}

func (w *webStripe) CancelWithComment(_ context.Context, _, comment string) error {
	w.cancelled++
	w.sub.Status, w.sub.CancelComment, w.sub.EndedAt = "canceled", comment, testNow
	return nil
}

func (w *webStripe) Invoice(context.Context, string) (billing.Invoice, error) {
	return billing.Invoice{AmountPaid: 1000, PeriodStart: testNow.AddDate(0, 0, -10), PeriodEnd: testNow.AddDate(0, 0, 20)}, nil
}

func (w *webStripe) PaidPaymentIntents(context.Context, string) ([]string, error) {
	return []string{"pi_1"}, nil
}

func (w *webStripe) RefundedPence(context.Context, string) (int64, error) { return w.refunded, nil }

func (w *webStripe) Refund(_ context.Context, _ string, pence int64, _ string) error {
	w.refunded += pence
	return nil
}

func (w *webStripe) CreateCustomer(context.Context, string, string, string) (string, error) {
	return "", nil
}

func (w *webStripe) CreateCheckoutSession(context.Context, billing.SessionParams, string) (string, string, error) {
	return "", "", nil
}

func (w *webStripe) CreatePortalSession(context.Context, string, string) (string, error) {
	return "", nil
}

func (w *webStripe) CheckoutSession(context.Context, string) (billing.CheckoutSession, error) {
	return billing.CheckoutSession{}, nil
}

func (w *webStripe) ScheduledPrice(context.Context, string) (billing.ScheduledPrice, error) {
	return billing.ScheduledPrice{}, nil
}

func (w *webStripe) CustomerSubscriptions(context.Context, string) ([]billing.Subscription, error) {
	return nil, nil
}

func (w *webStripe) CancelSubscription(context.Context, string) error { return nil }

func (w *webStripe) DeleteCustomer(context.Context, string) error { return nil }

func (w *webStripe) DisputeCustomer(context.Context, string) (string, error) { return "", nil }

func (w *webStripe) ChargeRefund(context.Context, string) (string, bool, error) {
	return "", false, nil
}

func TestPlayFlow_StripeIsCancelledOnlyByACoveringPurchase(t *testing.T) {
	f := newFlow(t)
	ctx := context.Background()
	stripe := &webStripe{sub: billing.Subscription{ID: "sub_1", UserID: userID, Status: "active", LatestInvoiceID: "in_1"}}
	f.svc.web = billing.NewService(stripe, f.ledger, f.store, f.auth0, f.notify, billing.Config{}, f.svc.now, slog.New(slog.DiscardHandler))
	f.seed(t, entitlements.SourceStripe, "sub_1")

	for name, edit := range map[string]func(*Subscription){
		"pending": func(s *Subscription) { s.State = statePending },
		"on-hold": func(s *Subscription) { s.State = stateOnHold },
		"paused":  func(s *Subscription) { s.State = statePaused },
		"cancelled": func(s *Subscription) {
			s.State, s.Items[0].AutoRenew = stateCanceled, false
		},
		"refused-test": func(s *Subscription) { s.Test = true },
	} {
		s := f.sub(userID, ProductPro, "monthly")
		edit(&s)
		f.play.subs[name] = s
		f.advance(time.Minute)
		if _, err := f.svc.ApplySubscription(ctx, name, verifyOrigin, userID); err != nil {
			t.Fatal(err)
		}
		if stripe.cancelled != 0 || stripe.refunded != 0 {
			t.Fatalf("%s cancelled stripe", name)
		}
	}

	f.play.subs["live"] = f.sub(userID, ProductPro, "monthly")
	f.advance(time.Minute)
	f.apply(t, "live", verifyOrigin)

	if stripe.cancelled != 1 || stripe.refunded == 0 {
		t.Fatalf("cancelled = %d, refunded = %d", stripe.cancelled, stripe.refunded)
	}
	if st, reason, _ := f.grant(t, entitlements.SourceStripe, "sub_1"); st != "revoked" || reason != "overlap_google" {
		t.Errorf("stripe = %s %s", st, reason)
	}
}
