package playbilling

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

func (f *fixture) reconcile(t *testing.T) (checked, failed, acknowledged int, err error) {
	t.Helper()
	return f.svc.Reconcile(context.Background())
}

// held puts a grant in the ledger and marks it due.
func (f *fixture) held(externalID string, source entitlements.Source, edit ...func(*entitlements.Grant)) {
	g := seedGrant(userID, externalID, source)
	for _, e := range edit {
		e(&g)
	}
	f.ledger.grants = append(f.ledger.grants, g)
	f.ledger.due = append(f.ledger.due, g)
}

// lapsed makes a grant give no access while it still says it is live.
func lapsed(g *entitlements.Grant) {
	end := testNow.AddDate(0, -3, 0)
	g.PeriodEnd = &end
}

func voidedPage(next string, purchases ...VoidedPurchase) VoidedPage {
	return VoidedPage{Purchases: purchases, NextPageToken: next}
}

func TestReconcile_AppliesDueGrantsAndRetriesAcknowledgement(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.held("sub", entitlements.SourceGoogle)
	f.held("life", entitlements.SourceGoogleLifetime)
	f.play.subs["sub"] = activeSub(ProductPro, "monthly")
	f.play.products["life"] = boughtLifetime()

	checked, failed, acknowledged, err := f.reconcile(t)

	if err != nil || checked != 2 || failed != 0 || acknowledged != 2 {
		t.Fatalf("checked %d, failed %d, acknowledged %d, err %v", checked, failed, acknowledged, err)
	}
	if f.ledger.dueWindow != 48*time.Hour {
		t.Errorf("window = %v", f.ledger.dueWindow)
	}
	if got := f.play.did("ack"); len(got) != 2 {
		t.Errorf("acknowledgements = %v", got)
	}
	if f.ledger.events[0].Source != entitlements.EventSourceReconcile {
		t.Errorf("event = %+v", f.ledger.events[0])
	}
}

func TestReconcile_OneFailureDoesNotStopTheRest(t *testing.T) {
	t.Parallel()
	for name, fail := range map[string]struct {
		call string
		err  error
	}{
		"google down": {"get bad", ErrUnavailable},
		"refused":     {"get bad", ErrRejected},
		"acknowledge": {"ack " + ProductPro + " bad", ErrUnavailable},
	} {
		f := newFixture(t)
		f.held("bad", entitlements.SourceGoogle)
		f.held("good", entitlements.SourceGoogle)
		f.play.subs["bad"] = activeSub(ProductPro, "monthly")
		f.play.subs["good"] = activeSub(ProductPro, "monthly")
		f.play.failOn[fail.call] = fail.err

		checked, failed, _, err := f.reconcile(t)

		if err == nil || checked != 2 || failed != 1 {
			t.Errorf("%s: checked %d, failed %d, err %v", name, checked, failed, err)
		}
		if len(f.play.did("get good")) == 0 {
			t.Errorf("%s: the second grant was skipped", name)
		}
		if g := f.ledger.grant("bad"); g.Status != entitlements.StatusActive || !g.AutoRenew {
			t.Errorf("%s: a failed lookup changed access: %+v", name, g)
		}
	}
}

func TestReconcile_UnknownTokenWithoutAccessLeavesTheQueue(t *testing.T) {
	t.Parallel()
	for name, edit := range map[string]func(*entitlements.Grant){
		"lapsed":  lapsed,
		"on hold": func(g *entitlements.Grant) { lapsed(g); g.Status = entitlements.StatusExpired },
	} {
		f := newFixture(t)
		f.held("gone", entitlements.SourceGoogle, edit)

		_, failed, _, err := f.reconcile(t)

		if err != nil || failed != 0 {
			t.Fatalf("%s: failed %d, %v", name, failed, err)
		}
		if g := f.ledger.grant("gone"); g.AutoRenew || g.Status != entitlements.StatusExpired {
			t.Errorf("%s: grant = %+v", name, g)
		}
		if len(f.notify.alerts) != 0 {
			t.Errorf("%s: alerts = %v", name, f.notify.alerts)
		}
	}
}

func TestReconcile_UnknownTokenWithAccessIsLeftAloneAndAlertedOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.held("gone", entitlements.SourceGoogle)
	f.held("lost-life", entitlements.SourceGoogleLifetime)

	for range 2 {
		if _, failed, _, err := f.reconcile(t); err != nil || failed != 0 {
			t.Fatalf("failed %d, %v", failed, err)
		}
	}

	for _, id := range []string{"gone", "lost-life"} {
		if g := f.ledger.grant(id); g.Status != entitlements.StatusActive {
			t.Errorf("%s: grant = %+v", id, g)
		}
	}
	if !f.ledger.grant("gone").AutoRenew {
		t.Error("auto renew changed")
	}
	want := []subscriptionevents.AlertKind{subscriptionevents.AlertRejected, subscriptionevents.AlertRejected}
	if !slices.Equal(f.notify.alerts, want) {
		t.Errorf("alerts = %v", f.notify.alerts)
	}
}

func TestReconcile_LeavesATestPurchaseAlone(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.held("test", entitlements.SourceGoogle, lapsed)
	s := activeSub(ProductPro, "monthly")
	s.Test = true
	f.play.subs["test"] = s

	_, failed, _, err := f.reconcile(t)

	if err != nil || failed != 0 || !f.ledger.grant("test").AutoRenew || len(f.notify.alerts) != 0 {
		t.Errorf("failed %d, err %v, grant %+v", failed, err, f.ledger.grant("test"))
	}
}

// voidedOnly holds a grant that is in the voided list but not due.
func voidedOnly(t *testing.T, externalID string, source entitlements.Source, reason int, edit ...func(*entitlements.Grant)) *fixture {
	t.Helper()
	f := newFixture(t)
	f.held(externalID, source, edit...)
	f.ledger.due = nil
	f.play.voided = map[string]VoidedPage{"": voidedPage("", VoidedPurchase{Token: externalID, Reason: reason})}
	return f
}

func TestReconcile_ARefundedOldOrderKeepsALiveSubscription(t *testing.T) {
	t.Parallel()
	f := voidedOnly(t, "sub", entitlements.SourceGoogle, 1)
	f.play.subs["sub"] = activeSub(ProductPro, "monthly")

	if _, _, _, err := f.reconcile(t); err != nil {
		t.Fatal(err)
	}

	if g := f.ledger.grant("sub"); g.Status != entitlements.StatusActive || g.RevokeReason != "" {
		t.Errorf("grant = %+v", g)
	}
}

func TestReconcile_VoidedReasons(t *testing.T) {
	t.Parallel()
	for reason, want := range map[int]entitlements.RevokeReason{
		0: entitlements.RevokeRefund, 1: entitlements.RevokeRefund, 2: entitlements.RevokeRefund,
		3: entitlements.RevokeRefund, 4: entitlements.RevokeRefund,
		5: entitlements.RevokeDispute, 6: entitlements.RevokeDispute, 7: entitlements.RevokeDispute,
		8: entitlements.RevokeRevoke,
	} {
		f := voidedOnly(t, "sub", entitlements.SourceGoogle, reason)
		s := activeSub(ProductPro, "monthly")
		s.State = stateExpired
		f.play.subs["sub"] = s

		if _, _, _, err := f.reconcile(t); err != nil {
			t.Fatal(err)
		}

		if g := f.ledger.grant("sub"); g.Status != entitlements.StatusRevoked || g.RevokeReason != want {
			t.Errorf("reason %d: grant = %+v", reason, g)
		}
	}
}

func TestReconcile_RevokesAVoidedLifetimeForGood(t *testing.T) {
	t.Parallel()
	f := voidedOnly(t, "life", entitlements.SourceGoogleLifetime, 7)
	f.play.products["life"] = boughtLifetime()

	if _, _, _, err := f.reconcile(t); err != nil {
		t.Fatal(err)
	}
	f.applyLifetime(t, "life", verifyOrigin)

	if g := f.ledger.grant("life"); g.Status != entitlements.StatusRevoked || g.RevokeReason != entitlements.RevokeDispute {
		t.Errorf("grant = %+v", g)
	}
	if len(f.notify.changes) != 1 {
		t.Errorf("changes = %v, want the lost plan", f.notify.changes)
	}
	if f.auth0.synced[0] != userID+" Free" {
		t.Errorf("auth0 = %v", f.auth0.synced)
	}
}

func TestReconcile_AnUnacknowledgedRefundAlertsOnce(t *testing.T) {
	t.Parallel()
	for name, revoked := range map[string]bool{"live": false, "revoked by the webhook": true} {
		f := voidedOnly(t, "life", entitlements.SourceGoogleLifetime, 8, func(g *entitlements.Grant) {
			if revoked {
				g.Status, g.RevokeReason = entitlements.StatusRevoked, entitlements.RevokeRefund
			}
		})

		for range 2 {
			if _, _, _, err := f.reconcile(t); err != nil {
				t.Fatal(err)
			}
		}

		want := []subscriptionevents.AlertKind{subscriptionevents.AlertUnacknowledgedRefund}
		if !slices.Equal(f.notify.alerts, want) {
			t.Errorf("%s: alerts = %v", name, f.notify.alerts)
		}
		if got := f.ledger.grant("life").Status; got != entitlements.StatusRevoked {
			t.Errorf("%s: status = %s", name, got)
		}
	}
}

func TestReconcile_RefinesARevokedGrantToDisputeOnce(t *testing.T) {
	t.Parallel()
	for _, before := range []entitlements.RevokeReason{entitlements.RevokeRefund, entitlements.RevokeRevoke, entitlements.RevokeOverlapApple} {
		f := voidedOnly(t, "sub", entitlements.SourceGoogle, 7, func(g *entitlements.Grant) {
			g.Status, g.RevokeReason = entitlements.StatusRevoked, before
		})
		want, writes := entitlements.RevokeDispute, 1
		if before == entitlements.RevokeOverlapApple {
			want, writes = before, 0
		}

		for range 2 {
			if _, failed, _, err := f.reconcile(t); err != nil || failed != 0 {
				t.Fatal(err)
			}
		}

		if g := f.ledger.grant("sub"); g.RevokeReason != want || g.Status != entitlements.StatusRevoked {
			t.Errorf("%s: grant = %+v", before, g)
		}
		if len(f.ledger.writes) != writes || len(f.play.did("get")) != 0 {
			t.Errorf("%s: writes = %v, calls = %v", before, f.ledger.writes, f.play.calls)
		}
		if len(f.notify.changes) != 0 || len(f.notify.alerts) != 0 || len(f.auth0.synced) != 0 {
			t.Errorf("%s: told someone: %v %v", before, f.notify.changes, f.notify.alerts)
		}
	}
}

func TestReconcile_ReadsEveryVoidedPageAndEachTokenOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.held("sub", entitlements.SourceGoogle)
	f.ledger.due = nil
	f.play.subs["sub"] = activeSub(ProductPro, "monthly")
	f.play.subs["sub"] = func() Subscription {
		s := f.play.subs["sub"]
		s.State, s.AckPending = stateExpired, false
		return s
	}()
	f.play.voided = map[string]VoidedPage{
		"":   voidedPage("p2", VoidedPurchase{Token: "stranger", Reason: 1}, VoidedPurchase{Token: "sub", Reason: 1}),
		"p2": voidedPage("", VoidedPurchase{Token: "sub", Reason: 7}, VoidedPurchase{}),
	}

	checked, _, _, err := f.reconcile(t)

	if err != nil || checked != 1 {
		t.Fatalf("checked %d, err %v", checked, err)
	}
	if got := f.play.did("get"); !slices.Equal(got, []string{"get sub"}) {
		t.Errorf("fetches = %v", got)
	}
	if got := f.ledger.grant("sub").RevokeReason; got != entitlements.RevokeDispute {
		t.Errorf("reason = %q, want the chargeback to win", got)
	}
}

func TestReconcile_StopsAPageLoop(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.play.voided = map[string]VoidedPage{"": voidedPage("p2"), "p2": voidedPage("p2")}

	_, failed, _, err := f.reconcile(t)

	if err == nil || failed != 1 || len(f.play.did("voided")) != 2 {
		t.Errorf("failed %d, err %v, calls %v", failed, err, f.play.calls)
	}
}

func TestReconcile_AFailedStepLeavesTheOthers(t *testing.T) {
	t.Parallel()
	for name, broken := range map[string]func(*fixture){
		"due list":    func(f *fixture) { f.ledger.dueErr = errors.New("db down") },
		"voided page": func(f *fixture) { f.play.failOn["voided p2"] = ErrUnavailable },
	} {
		f := newFixture(t)
		f.held("sub", entitlements.SourceGoogle)
		f.held("life", entitlements.SourceGoogleLifetime, func(g *entitlements.Grant) { g.UserID = otherID })
		f.ledger.due = f.ledger.due[:1]
		f.play.subs["sub"] = activeSub(ProductPro, "monthly")
		f.play.voided = map[string]VoidedPage{"": voidedPage("p2", VoidedPurchase{Token: "life", Reason: 1})}
		f.ledger.candidates = []string{userID}
		broken(f)

		_, failed, _, err := f.reconcile(t)

		if err == nil || failed != 1 {
			t.Errorf("%s: failed %d, err %v", name, failed, err)
		}
		if got := f.ledger.grant("life").Status; got != entitlements.StatusRevoked {
			t.Errorf("%s: voided list not applied: %s", name, got)
		}
		if !slices.Contains(f.web.settled, userID) {
			t.Errorf("%s: overlaps not settled", name)
		}
	}
}

func TestReconcile_SettlesOverlapCandidates(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.ledger.candidates = []string{userID, otherID}
	f.web.err = errors.New("stripe down")

	checked, failed, _, err := f.reconcile(t)

	if err == nil || checked != 2 || failed != 2 || !slices.Equal(f.web.settled, f.ledger.candidates) {
		t.Errorf("checked %d, failed %d, settled %v, err %v", checked, failed, f.web.settled, err)
	}
}

func TestReconcile_StopsWithItsContext(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.held("sub", entitlements.SourceGoogle)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, _, _, err := f.svc.Reconcile(ctx)

	if !errors.Is(err, context.Canceled) || len(f.play.did("get")) != 0 {
		t.Errorf("err = %v, calls = %v", err, f.play.calls)
	}
}

func TestReconcile_LogsNoToken(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	var logs bytes.Buffer
	f.svc.logger = slog.New(slog.NewTextHandler(&logs, nil))
	f.held(secretToken, entitlements.SourceGoogle)
	f.play.failOn["get "+secretToken] = ErrRejected
	f.play.voided = map[string]VoidedPage{"": voidedPage("", VoidedPurchase{Token: secretToken, Reason: 8})}

	_, _, _, err := f.reconcile(t)

	if err == nil {
		t.Fatal("want a failure")
	}
	assertNoToken(t, err.Error()+logs.String())
	if strings.Contains(logs.String(), userID+" ") {
		t.Error("logs name the user")
	}
}

func TestSettleOverlaps_CorrectsAStaleRenewal(t *testing.T) {
	t.Parallel()
	cancelled := activeSub(ProductPro, "monthly")
	cancelled.State, cancelled.Items[0].AutoRenew = stateCanceled, false
	for name, tc := range map[string]struct {
		cancelErr error
		atGoogle  *Subscription
		edit      func(*entitlements.Grant)
		renews    bool
		alerts    int
		wantErr   bool
	}{
		"already cancelled":             {cancelErr: ErrRejected, atGoogle: &cancelled},
		"still renewing":                {cancelErr: ErrRejected, atGoogle: ptr(activeSub(ProductPro, "monthly")), renews: true, wantErr: true},
		"unknown, no access":            {cancelErr: ErrMissing, edit: lapsed},
		"unknown, with access":          {cancelErr: ErrMissing, renews: true, alerts: 1},
		"missing but fetch still knows": {cancelErr: ErrMissing, atGoogle: &cancelled},
	} {
		f := newFixture(t)
		g := seedGrant(userID, "sub", entitlements.SourceGoogle)
		if tc.edit != nil {
			tc.edit(&g)
		}
		f.ledger.grants = []entitlements.Grant{seedGrant(userID, "life", entitlements.SourceGoogleLifetime), g}
		if tc.atGoogle != nil {
			f.play.subs["sub"] = *tc.atGoogle
		}
		f.play.failOn["cancel sub USER_REQUESTED_STOP_RENEWALS"] = tc.cancelErr

		var err error
		for range 2 {
			err = f.svc.SettleOverlaps(context.Background(), userID)
		}

		if (err != nil) != tc.wantErr {
			t.Errorf("%s: err = %v", name, err)
		}
		if got := f.ledger.grant("sub").AutoRenew; got != tc.renews {
			t.Errorf("%s: auto renew = %v", name, got)
		}
		if len(f.notify.alerts) != tc.alerts {
			t.Errorf("%s: alerts = %v", name, f.notify.alerts)
		}
	}
}

func ptr[T any](v T) *T { return &v }
