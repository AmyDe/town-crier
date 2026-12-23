package subscriptions

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

// fakeLedger holds grants in memory and derives the users row with the real
// projection.
type fakeLedger struct {
	grants     []entitlements.Grant
	cache      entitlements.Cache
	seen       map[string]bool
	err        error
	writes     int
	records    []entitlements.Event
	lastChange []entitlements.Change
}

func (f *fakeLedger) Write(_ context.Context, _ string, build entitlements.Builder) (entitlements.WriteResult, error) {
	f.writes++
	if f.err != nil {
		return entitlements.WriteResult{}, f.err
	}
	if f.seen == nil {
		f.seen = map[string]bool{}
	}
	changes, err := build(f.cache, f.grants)
	if err != nil {
		return entitlements.WriteResult{}, err
	}
	f.lastChange = changes
	res := entitlements.WriteResult{Before: f.cache}
	for _, c := range changes {
		res.Outcomes = append(res.Outcomes, f.apply(c))
	}
	f.cache = entitlements.Project(f.cache, f.grants, testNow)
	res.After, res.Grants = f.cache, f.grants
	return res, nil
}

func (f *fakeLedger) apply(c entitlements.Change) entitlements.Outcome {
	if id := c.Event.ExternalEventID; id != "" {
		if f.seen[id] {
			return entitlements.OutcomeDuplicate
		}
		f.seen[id] = true
	}
	at := -1
	var existing *entitlements.Grant
	for i, g := range f.grants {
		if g.Source == c.Source && g.ExternalID == c.ExternalID {
			copied := g
			at, existing = i, &copied
		}
	}
	if existing != nil && c.EventAt.Before(existing.LastEventAt) {
		return entitlements.OutcomeIgnoredStale
	}
	if c.Mutate == nil {
		return entitlements.OutcomeApplied
	}
	g := c.Mutate(existing)
	if g == nil {
		return entitlements.OutcomeApplied
	}
	g.Source, g.ExternalID, g.LastEventAt = c.Source, c.ExternalID, c.EventAt
	if at < 0 {
		f.grants = append(f.grants, *g)
	} else {
		f.grants[at] = *g
	}
	return entitlements.OutcomeApplied
}

func (f *fakeLedger) Record(_ context.Context, e entitlements.Event) (entitlements.Outcome, error) {
	if f.err != nil {
		return "", f.err
	}
	f.records = append(f.records, e)
	return e.Outcome, nil
}

type activationSpy struct{ users []string }

func (a *activationSpy) hook(_ context.Context, userID string) { a.users = append(a.users, userID) }

func usePrimary(d *processorTestDeps, ledger *fakeLedger, spy *activationSpy) {
	opts := []Option{WithLedger(ledger)}
	if spy != nil {
		opts = append(opts, WithAppleActivationHook(spy.hook))
	}
	d.processor = NewNotificationProcessor(d.verifier, d.byTxn, d.auth0, d.idempotency, testBundleID, testAllowedEnvs,
		d.notifier, slog.New(slog.DiscardHandler), opts...)
	d.processor.now = func() time.Time { return testNow }
}

func newPrimaryProcessor(t *testing.T, ledger *fakeLedger, notificationType string) *processorTestDeps {
	t.Helper()
	d := newTestProcessor(testAllowedEnvs)
	usePrimary(d, ledger, nil)
	d.byTxn.profile = freshProfile(t)
	d.verifier.results["hdr.OUTER.sig"] = signedNotificationJSON(notificationType, "uuid-1")
	d.verifier.results["INNER"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())
	return d
}

func stripeGrant() entitlements.Grant {
	end := testNow.AddDate(0, 1, 0)
	return entitlements.Grant{Source: entitlements.SourceStripe, ExternalID: "sub_1", Tier: entitlements.TierPro,
		ProductID: "pro_monthly", BillingInterval: entitlements.IntervalMonth, Status: entitlements.StatusActive, PeriodEnd: &end, AutoRenew: true}
}

func TestPrimary_RefundOfAnOldAppleTransactionKeepsTheStripeTier(t *testing.T) {
	t.Parallel()
	ledger := &fakeLedger{grants: []entitlements.Grant{stripeGrant()}}
	ledger.cache = entitlements.Project(entitlements.Cache{}, ledger.grants, testNow)
	d := newPrimaryProcessor(t, ledger, "REFUND")

	process(t, d)

	if ledger.cache.Tier != entitlements.TierPro || ledger.cache.SubscriptionExpiry == nil {
		t.Errorf("cache = %+v", ledger.cache)
	}
	if d.byTxn.saved != nil {
		t.Error("primary mode saved the profile directly")
	}
	for _, c := range d.notifier.calls {
		if c.before != c.after {
			t.Errorf("notified a change: %+v", c)
		}
	}
}

func TestPrimary_StaleEventChangesNothing(t *testing.T) {
	t.Parallel()
	end := testNow.AddDate(0, 1, 0)
	ledger := &fakeLedger{grants: []entitlements.Grant{{Source: entitlements.SourceApple, ExternalID: "orig-1",
		Tier: entitlements.TierPro, Status: entitlements.StatusActive, PeriodEnd: &end, LastEventAt: ledgerSigned.Add(time.Hour)}}}
	d := newPrimaryProcessor(t, ledger, "REFUND")

	wasNew, err := d.processor.Process(context.Background(), "hdr.OUTER.sig")

	if err != nil || wasNew || ledger.grants[0].Status != entitlements.StatusActive {
		t.Errorf("wasNew = %v, err = %v, grant = %+v", wasNew, err, ledger.grants[0])
	}
}

func TestPrimary_ActivationSyncsNotifiesAndReportsIt(t *testing.T) {
	t.Parallel()
	ledger := &fakeLedger{}
	d := newPrimaryProcessor(t, ledger, "SUBSCRIBED")
	spy := &activationSpy{}
	usePrimary(d, ledger, spy)

	process(t, d)

	if len(d.auth0.tiers) != 1 || d.auth0.tiers[0] != "Pro" || len(d.notifier.calls) != 1 {
		t.Errorf("auth0 = %v, notified = %+v", d.auth0.tiers, d.notifier.calls)
	}
	if len(spy.users) != 1 || spy.users[0] != testUserID {
		t.Errorf("activations = %v", spy.users)
	}
}

func TestPrimary_RetryAfterAFailedTierSyncSyncsAgain(t *testing.T) {
	t.Parallel()
	ledger := &fakeLedger{}
	d := newPrimaryProcessor(t, ledger, "SUBSCRIBED")
	d.auth0.err = errors.New("auth0 down")
	if _, err := d.processor.Process(context.Background(), "hdr.OUTER.sig"); err == nil {
		t.Fatal("want the Auth0 failure so Apple retries")
	}
	d.auth0.err = nil

	process(t, d)

	if len(d.auth0.tiers) != 2 || d.auth0.tiers[1] != "Pro" {
		t.Errorf("auth0 = %v", d.auth0.tiers)
	}
	if len(d.idempotency.marked) != 1 {
		t.Errorf("marked = %v", d.idempotency.marked)
	}
}

func TestPrimary_LedgerFailureFailsTheNotification(t *testing.T) {
	t.Parallel()
	d := newPrimaryProcessor(t, &fakeLedger{err: errors.New("db down")}, "SUBSCRIBED")

	_, err := d.processor.Process(context.Background(), "hdr.OUTER.sig")

	if err == nil || len(d.idempotency.marked) != 0 || d.byTxn.saved != nil {
		t.Errorf("err = %v, marked = %v", err, d.idempotency.marked)
	}
}

func TestPrimary_ClaimedTransactionIsRecordedAsRejected(t *testing.T) {
	t.Parallel()
	ledger := &fakeLedger{}
	d := newPrimaryProcessor(t, ledger, "SUBSCRIBED")
	d.processor.ledger = claimedLedger{ledger}

	process(t, d)

	if len(ledger.records) != 1 || ledger.records[0].Outcome != entitlements.OutcomeRejected || ledger.records[0].ExternalEventID != "uuid-1" {
		t.Errorf("records = %+v", ledger.records)
	}
	if len(d.idempotency.marked) != 1 {
		t.Errorf("marked = %v", d.idempotency.marked)
	}
}

type claimedLedger struct{ *fakeLedger }

func (claimedLedger) Write(context.Context, string, entitlements.Builder) (entitlements.WriteResult, error) {
	return entitlements.WriteResult{}, entitlements.ErrTransactionClaimed
}

func TestPrimary_UnknownSubscriberIsRecorded(t *testing.T) {
	t.Parallel()
	ledger := &fakeLedger{}
	d := newPrimaryProcessor(t, ledger, "SUBSCRIBED")
	d.byTxn.profile = nil

	process(t, d)

	if ledger.writes != 0 || len(ledger.records) != 1 || ledger.records[0].Outcome != entitlements.OutcomeNoUser || ledger.records[0].GrantExternalID != "orig-1" {
		t.Errorf("records = %+v", ledger.records)
	}
}

func usePrimaryHandler(t *testing.T, ledger *fakeLedger) *testDeps {
	t.Helper()
	d := newTestDeps()
	d.mux = http.NewServeMux()
	Routes(d.mux, d.verifier, d.byUser, d.byTxn, d.auth0, d.idempotency, testBundleID, testAllowedEnvs, d.notifier,
		func() time.Time { return testNow }, slog.New(slog.DiscardHandler), WithLedger(ledger))
	d.byUser.profile = freshProfile(t)
	return d
}

func TestPrimaryVerify_LapsedOnlyKeepsAccessFromAnotherSource(t *testing.T) {
	t.Parallel()
	ledger := &fakeLedger{grants: []entitlements.Grant{stripeGrant()}}
	d := usePrimaryHandler(t, ledger)
	d.verifier.results["OLD"] = txnJSON(ProductPersonalMonthly, testBundleID, "orig-old", pastExpiryMs())

	resp := verifyTier(t, d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"OLD"}`, true))

	if resp.Tier != "Pro" || d.byUser.saved != nil {
		t.Errorf("resp = %+v", resp)
	}
	if len(ledger.grants) != 2 || ledger.grants[1].Status != entitlements.StatusExpired {
		t.Errorf("grants = %+v", ledger.grants)
	}
}

func TestPrimaryVerify_ActivatesFromTheLedger(t *testing.T) {
	t.Parallel()
	ledger := &fakeLedger{}
	d := usePrimaryHandler(t, ledger)
	d.verifier.results["NEW"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())

	resp := verifyTier(t, d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"NEW"}`, true))

	if resp.Tier != "Pro" || resp.SubscriptionExpiry == nil || ledger.cache.OriginalTransactionID != "orig-1" {
		t.Errorf("resp = %+v, cache = %+v", resp, ledger.cache)
	}
	if len(d.auth0.tiers) != 1 || d.auth0.tiers[0] != "Pro" || !ledger.lastChange[0].MustOwn {
		t.Errorf("auth0 = %v, changes = %+v", d.auth0.tiers, ledger.lastChange)
	}
}

func TestPrimaryVerify_TransactionOfAnotherUser(t *testing.T) {
	t.Parallel()
	other := &profiles.UserProfile{UserID: "someone-else"}
	for name, tc := range map[string]struct {
		expires int64
		status  int
	}{
		"gives access": {futureExpiryMs(), http.StatusConflict},
		"lapsed":       {pastExpiryMs(), http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ledger := &fakeLedger{}
			d := usePrimaryHandler(t, ledger)
			d.byTxn.profile = other
			d.verifier.results["JWS"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", tc.expires)

			rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"JWS"}`, true)

			if rec.Code != tc.status || len(ledger.grants) != 0 {
				t.Errorf("status = %d, grants = %+v", rec.Code, ledger.grants)
			}
		})
	}
}

func TestPrimaryVerify_Failures(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		err    error
		status int
	}{
		"claimed":     {entitlements.ErrTransactionClaimed, http.StatusConflict},
		"owned":       {entitlements.ErrGrantOwnedByOther, http.StatusConflict},
		"ledger down": {errors.New("db down"), http.StatusInternalServerError},
		"erased":      {entitlements.ErrUserNotFound, http.StatusNotFound},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			d := usePrimaryHandler(t, &fakeLedger{err: tc.err})
			d.verifier.results["JWS"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())

			rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"JWS"}`, true)

			if rec.Code != tc.status || len(d.auth0.tiers) != 0 {
				t.Errorf("status = %d, auth0 = %v", rec.Code, d.auth0.tiers)
			}
		})
	}
}
