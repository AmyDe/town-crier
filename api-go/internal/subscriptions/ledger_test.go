package subscriptions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
)

type applyCall struct {
	userID  string
	changes []entitlements.Change
}

type spyLedger struct {
	owners       map[string]string
	ownerSources []entitlements.Source
	err          error
	applies      []applyCall
	records      []entitlements.Event
	calls        int
}

func (s *spyLedger) Apply(_ context.Context, userID string, changes ...entitlements.Change) (entitlements.Result, error) {
	s.calls++
	s.applies = append(s.applies, applyCall{userID: userID, changes: changes})
	return entitlements.Result{}, s.err
}

func (s *spyLedger) ApplyFunc(context.Context, string, entitlements.Builder) (entitlements.Result, error) {
	s.calls++
	return entitlements.Result{}, s.err
}

func (s *spyLedger) Record(_ context.Context, e entitlements.Event) (entitlements.Outcome, error) {
	s.calls++
	s.records = append(s.records, e)
	return e.Outcome, s.err
}

func (s *spyLedger) Owner(_ context.Context, externalID string, sources ...entitlements.Source) (string, error) {
	s.calls++
	s.ownerSources = sources
	if s.err != nil {
		return "", s.err
	}
	if user, ok := s.owners[externalID]; ok {
		return user, nil
	}
	return "", entitlements.ErrGrantNotFound
}

func (s *spyLedger) shadow() *entitlements.Shadow {
	return entitlements.NewShadow(s, slog.New(slog.DiscardHandler))
}

var (
	ledgerSigned  = testNow.Add(-time.Minute)
	ledgerExpires = testNow.AddDate(0, 1, 0)
	ledgerOld     = testNow.AddDate(0, -2, 0)
)

func ledgerTxn(product string) DecodedTransaction {
	return DecodedTransaction{
		OriginalTransactionID: "orig-1", ProductID: product, PurchaseDate: ledgerOld,
		ExpiresDate: ledgerExpires, SignedDate: ledgerSigned,
	}
}

func lifetimeLedgerTxn() DecodedTransaction {
	t := ledgerTxn(ProductProLifetime)
	t.Type, t.ExpiresDate = TransactionTypeNonConsumable, time.Time{}
	return t
}

func existingGrant(status entitlements.Status, edit ...func(*entitlements.Grant)) *entitlements.Grant {
	end := testNow.AddDate(0, 0, 5)
	g := &entitlements.Grant{
		Tier: entitlements.TierPersonal, ProductID: ProductPersonalMonthly,
		BillingInterval: entitlements.IntervalMonth, Status: status, PeriodEnd: &end, AutoRenew: true,
	}
	for _, e := range edit {
		e(g)
	}
	return g
}

// summary renders the fields the mapping rules decide.
func summary(g *entitlements.Grant) string {
	if g == nil {
		return "none"
	}
	at := func(t *time.Time) string {
		if t == nil {
			return "-"
		}
		return t.Format(time.DateOnly)
	}
	return fmt.Sprintf("%s %s %s end=%s grace=%s renew=%t trial=%t had=%t reason=%s",
		g.Status, g.Tier, g.BillingInterval, at(g.PeriodEnd), at(g.GraceUntil), g.AutoRenew, g.InTrial, g.HadTrial, g.RevokeReason)
}

func TestNotificationMutation(t *testing.T) {
	t.Parallel()
	const (
		end      = "2026-07-13"
		oldEnd   = "2026-06-18"
		sub      = "active Pro month end=" + end + " grace=- renew=true trial=false had=false reason="
		lifetime = "active Pro lifetime end=- grace=- renew=false trial=false had=false reason="
	)
	off := boolPtr(false)
	graceSet := func(g *entitlements.Grant) { g.GraceUntil = &ledgerOld }
	for name, tc := range map[string]struct {
		notifType, subtype string
		renew              *bool
		graceEnd           time.Time
		txn                DecodedTransaction
		existing           *entitlements.Grant
		want               string
	}{
		"subscribed new":         {notifType: "SUBSCRIBED", txn: ledgerTxn(ProductProMonthly), want: sub},
		"offer redeemed":         {notifType: "OFFER_REDEEMED", txn: ledgerTxn(ProductProMonthly), want: sub},
		"renew clears grace":     {notifType: "DID_RENEW", txn: ledgerTxn(ProductProMonthly), existing: existingGrant(entitlements.StatusGrace, graceSet), want: sub},
		"renew clears revoke":    {notifType: "DID_RENEW", txn: ledgerTxn(ProductProMonthly), existing: existingGrant(entitlements.StatusRevoked, func(g *entitlements.Grant) { g.RevokeReason = entitlements.RevokeRefund }), want: sub},
		"renew keeps auto renew": {notifType: "DID_RENEW", txn: ledgerTxn(ProductProMonthly), existing: existingGrant(entitlements.StatusActive, func(g *entitlements.Grant) { g.AutoRenew = false }), want: "active Pro month end=" + end + " grace=- renew=false trial=false had=false reason="},
		"renewal info wins":      {notifType: "SUBSCRIBED", renew: off, txn: ledgerTxn(ProductProMonthly), want: "active Pro month end=" + end + " grace=- renew=false trial=false had=false reason="},
		"trial": {notifType: "SUBSCRIBED", txn: func() DecodedTransaction {
			x := ledgerTxn(ProductPersonalMonthly)
			x.OfferDiscountType = OfferDiscountFreeTrial
			return x
		}(), want: "active Personal month end=" + end + " grace=- renew=true trial=true had=true reason="},
		"trial stays had":                         {notifType: "DID_RENEW", txn: ledgerTxn(ProductProAnnual), existing: existingGrant(entitlements.StatusActive, func(g *entitlements.Grant) { g.HadTrial = true }), want: "active Pro year end=" + end + " grace=- renew=true trial=false had=true reason="},
		"upgrade":                                 {notifType: "DID_CHANGE_RENEWAL_PREF", subtype: "UPGRADE", txn: ledgerTxn(ProductProMonthly), existing: existingGrant(entitlements.StatusActive), want: sub},
		"downgrade":                               {notifType: "DID_CHANGE_RENEWAL_PREF", subtype: "DOWNGRADE", txn: ledgerTxn(ProductPersonalMonthly), want: "none"},
		"activation unknown product":              {notifType: "SUBSCRIBED", txn: ledgerTxn("unknown"), want: "none"},
		"renew status from info":                  {notifType: "DID_CHANGE_RENEWAL_STATUS", renew: off, txn: ledgerTxn(ProductProMonthly), existing: existingGrant(entitlements.StatusActive), want: "active Personal month end=" + oldEnd + " grace=- renew=false trial=false had=false reason="},
		"renew status from subtype":               {notifType: "DID_CHANGE_RENEWAL_STATUS", subtype: "AUTO_RENEW_DISABLED", txn: ledgerTxn(ProductProMonthly), existing: existingGrant(entitlements.StatusExpired), want: "expired Personal month end=" + oldEnd + " grace=- renew=false trial=false had=false reason="},
		"renew status enabled, revoked stays off": {notifType: "DID_CHANGE_RENEWAL_STATUS", subtype: "AUTO_RENEW_ENABLED", txn: ledgerTxn(ProductProMonthly), existing: existingGrant(entitlements.StatusRevoked, func(g *entitlements.Grant) { g.AutoRenew = false }), want: "revoked Personal month end=" + oldEnd + " grace=- renew=false trial=false had=false reason="},
		"renew status unknown":                    {notifType: "DID_CHANGE_RENEWAL_STATUS", txn: ledgerTxn(ProductProMonthly), want: "none"},
		"renew status new grant":                  {notifType: "DID_CHANGE_RENEWAL_STATUS", renew: off, txn: ledgerTxn(ProductProMonthly), want: "active Pro month end=" + end + " grace=- renew=false trial=false had=false reason="},
		"grace":                                   {notifType: "DID_FAIL_TO_RENEW", subtype: "GRACE_PERIOD", txn: ledgerTxn(ProductProMonthly), existing: existingGrant(entitlements.StatusActive), want: "grace Personal month end=" + oldEnd + " grace=" + end + " renew=true trial=false had=false reason="},
		"grace new grant":                         {notifType: "DID_FAIL_TO_RENEW", subtype: "GRACE_PERIOD", txn: ledgerTxn(ProductProMonthly), want: "grace Pro month end=" + end + " grace=" + end + " renew=true trial=false had=false reason="},
		"grace with apple end":                    {notifType: "DID_FAIL_TO_RENEW", subtype: "GRACE_PERIOD", graceEnd: testNow.AddDate(0, 2, 0), txn: ledgerTxn(ProductProMonthly), existing: existingGrant(entitlements.StatusActive), want: "grace Personal month end=" + oldEnd + " grace=2026-08-13 renew=true trial=false had=false reason="},
		"grace never resurrects expired":          {notifType: "DID_FAIL_TO_RENEW", subtype: "GRACE_PERIOD", txn: ledgerTxn(ProductProMonthly), existing: existingGrant(entitlements.StatusExpired), want: "none"},
		"grace never resurrects revoked":          {notifType: "DID_FAIL_TO_RENEW", subtype: "GRACE_PERIOD", txn: ledgerTxn(ProductProMonthly), existing: existingGrant(entitlements.StatusRevoked), want: "none"},
		"fail to renew":                           {notifType: "DID_FAIL_TO_RENEW", txn: ledgerTxn(ProductProMonthly), existing: existingGrant(entitlements.StatusActive), want: "expired Personal month end=" + oldEnd + " grace=- renew=true trial=false had=false reason="},
		"expired":                                 {notifType: "EXPIRED", txn: ledgerTxn(ProductProMonthly), existing: existingGrant(entitlements.StatusActive), want: "expired Personal month end=" + oldEnd + " grace=- renew=true trial=false had=false reason="},
		"expired new grant":                       {notifType: "EXPIRED", txn: ledgerTxn(ProductProMonthly), want: "expired Pro month end=" + end + " grace=- renew=false trial=false had=false reason="},
		"grace period expired":                    {notifType: "GRACE_PERIOD_EXPIRED", txn: ledgerTxn(ProductProMonthly), existing: existingGrant(entitlements.StatusGrace, graceSet), want: "expired Personal month end=" + oldEnd + " grace=- renew=true trial=false had=false reason="},
		"expired keeps revoked":                   {notifType: "EXPIRED", txn: ledgerTxn(ProductProMonthly), existing: existingGrant(entitlements.StatusRevoked), want: "none"},
		"expired unknown product no grant":        {notifType: "EXPIRED", txn: ledgerTxn("unknown"), want: "none"},
		"expired unknown product with grant":      {notifType: "EXPIRED", txn: ledgerTxn("unknown"), existing: existingGrant(entitlements.StatusActive), want: "expired Personal month end=" + oldEnd + " grace=- renew=true trial=false had=false reason="},
		"refund":                                  {notifType: "REFUND", txn: ledgerTxn(ProductProMonthly), existing: existingGrant(entitlements.StatusActive), want: "revoked Personal month end=" + oldEnd + " grace=- renew=false trial=false had=false reason=refund"},
		"revoke new grant":                        {notifType: "REVOKE", txn: ledgerTxn(ProductProMonthly), want: "revoked Pro month end=" + end + " grace=- renew=false trial=false had=false reason=revoke"},
		"other type":                              {notifType: "PRICE_INCREASE", txn: ledgerTxn(ProductProMonthly), want: "none"},
		"lifetime charge":                         {notifType: "ONE_TIME_CHARGE", txn: lifetimeLedgerTxn(), want: lifetime},
		"lifetime refund reversed":                {notifType: "REFUND_REVERSED", txn: lifetimeLedgerTxn(), existing: &entitlements.Grant{Status: entitlements.StatusRevoked, RevokeReason: entitlements.RevokeRefund}, want: lifetime},
		"lifetime refund":                         {notifType: "REFUND", txn: lifetimeLedgerTxn(), existing: &entitlements.Grant{Tier: entitlements.TierPro, BillingInterval: entitlements.IntervalLifetime, Status: entitlements.StatusActive}, want: "revoked Pro lifetime end=- grace=- renew=false trial=false had=false reason=refund"},
		"lifetime revoke new grant":               {notifType: "REVOKE", txn: lifetimeLedgerTxn(), want: "revoked Pro lifetime end=- grace=- renew=false trial=false had=false reason=revoke"},
		"lifetime other":                          {notifType: "EXPIRED", txn: lifetimeLedgerTxn(), want: "none"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			n := DecodedNotification{NotificationType: tc.notifType, Subtype: tc.subtype, AutoRenew: tc.renew, GracePeriodExpiresDate: tc.graceEnd}
			var got *entitlements.Grant
			if mutate := notificationMutation(n, tc.txn, ledgerSigned); mutate != nil {
				got = mutate(tc.existing)
			}
			if summary(got) != tc.want {
				t.Errorf("got  %s\nwant %s", summary(got), tc.want)
			}
		})
	}
}

func TestNotificationMutation_LifetimeRecordsPurchase(t *testing.T) {
	t.Parallel()
	g := notificationMutation(DecodedNotification{NotificationType: "ONE_TIME_CHARGE"}, lifetimeLedgerTxn(), ledgerSigned)(nil)
	if g.PurchasedAt == nil || !g.PurchasedAt.Equal(ledgerOld) || g.ProductID != ProductProLifetime {
		t.Errorf("grant = %+v", g)
	}
}

func TestVerifyChanges(t *testing.T) {
	t.Parallel()
	with := func(edit func(*DecodedTransaction)) DecodedTransaction {
		x := ledgerTxn(ProductProMonthly)
		edit(&x)
		return x
	}
	for name, tc := range map[string]struct {
		txns     []DecodedTransaction
		existing *entitlements.Grant
		want     []string
	}{
		"live": {txns: []DecodedTransaction{ledgerTxn(ProductProMonthly)}, want: []string{"apple active Pro month end=2026-07-13 grace=- renew=true trial=false had=false reason="}},
		"live keeps auto renew": {
			txns:     []DecodedTransaction{ledgerTxn(ProductProMonthly)},
			existing: existingGrant(entitlements.StatusActive, func(g *entitlements.Grant) { g.AutoRenew = false }),
			want:     []string{"apple active Pro month end=2026-07-13 grace=- renew=false trial=false had=false reason="},
		},
		"expired now": {
			txns: []DecodedTransaction{with(func(x *DecodedTransaction) { x.ExpiresDate = testNow })},
			want: []string{"apple expired Pro month end=2026-06-13 grace=- renew=false trial=false had=false reason="},
		},
		"revoked": {
			txns: []DecodedTransaction{with(func(x *DecodedTransaction) { x.RevocationDate = ledgerOld })},
			want: []string{"apple revoked Pro month end=2026-07-13 grace=- renew=false trial=false had=false reason=refund"},
		},
		"lifetime": {
			txns: []DecodedTransaction{lifetimeLedgerTxn()},
			want: []string{"apple_lifetime active Pro lifetime end=- grace=- renew=false trial=false had=false reason="},
		},
		"latest purchase per original id": {
			txns: []DecodedTransaction{
				with(func(x *DecodedTransaction) { x.PurchaseDate = testNow }),
				with(func(x *DecodedTransaction) { x.ExpiresDate = testNow.AddDate(2, 0, 0) }),
			},
			want: []string{"apple active Pro month end=2026-07-13 grace=- renew=true trial=false had=false reason="},
		},
		"tie goes to latest expiry": {
			txns: []DecodedTransaction{
				with(func(x *DecodedTransaction) { x.ExpiresDate = ledgerOld }),
				ledgerTxn(ProductProMonthly),
			},
			want: []string{"apple active Pro month end=2026-07-13 grace=- renew=true trial=false had=false reason="},
		},
		"unknown product left out": {txns: []DecodedTransaction{ledgerTxn("unknown")}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			var got []string
			for _, c := range verifyChanges(tc.txns, testNow) {
				if c.ExternalID != "orig-1" || !c.EventAt.Equal(ledgerSigned) || c.Event.EventType != "verify" ||
					c.Event.Source != entitlements.EventSourceApple || c.Event.ExternalEventID != "" {
					t.Errorf("change = %+v", c)
				}
				got = append(got, string(c.Source)+" "+summary(c.Mutate(tc.existing)))
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got  %v\nwant %v", got, tc.want)
			}
		})
	}
}

func TestActivate_AutoRenew(t *testing.T) {
	t.Parallel()
	var (
		past   = testNow.AddDate(0, 0, -10)
		recent = testNow.AddDate(0, 0, -1)
		future = testNow.AddDate(0, 0, 5)
		later  = testNow.AddDate(0, 1, 0)
	)
	window := func(purchased, expires time.Time) DecodedTransaction {
		x := ledgerTxn(ProductProMonthly)
		x.PurchaseDate, x.ExpiresDate = purchased, expires
		return x
	}
	cancelled := func(status entitlements.Status, end time.Time, edit ...func(*entitlements.Grant)) *entitlements.Grant {
		g := existingGrant(status, edit...)
		g.PeriodEnd, g.AutoRenew = &end, false
		return g
	}
	graceUntil := func(until time.Time) func(*entitlements.Grant) {
		return func(g *entitlements.Grant) { g.GraceUntil = &until }
	}
	for name, tc := range map[string]struct {
		txn      DecodedTransaction
		status   *bool
		existing *entitlements.Grant
		want     bool
	}{
		"expired then bought again":            {txn: window(recent, later), existing: cancelled(entitlements.StatusExpired, past), want: true},
		"revoked then bought again":            {txn: window(recent, later), existing: cancelled(entitlements.StatusRevoked, past), want: true},
		"bought again before the lapse is set": {txn: window(recent, later), existing: cancelled(entitlements.StatusActive, past), want: true},
		"bought again after grace ran out": {txn: window(recent, later),
			existing: cancelled(entitlements.StatusGrace, past, graceUntil(testNow.AddDate(0, 0, -5))), want: true},
		"explicit off wins":                     {txn: window(recent, later), status: boolPtr(false), existing: cancelled(entitlements.StatusExpired, past)},
		"cancelled and still running":           {txn: window(ledgerOld, future), existing: cancelled(entitlements.StatusActive, future)},
		"cancelled, period over, same purchase": {txn: window(ledgerOld, past), existing: cancelled(entitlements.StatusActive, past)},
		"renewal starts where the period ended": {txn: window(past, later), existing: cancelled(entitlements.StatusActive, past)},
		"old purchase after expiry":             {txn: window(ledgerOld, past), existing: cancelled(entitlements.StatusExpired, past)},
		"older purchase after expiry":           {txn: window(ledgerOld, ledgerOld.AddDate(0, 1, 0)), existing: cancelled(entitlements.StatusExpired, past)},
		"old purchase after revocation":         {txn: window(ledgerOld, future), existing: cancelled(entitlements.StatusRevoked, future)},
		"purchase during grace":                 {txn: window(recent, later), existing: cancelled(entitlements.StatusGrace, past, graceUntil(future))},
		"upgrade before the period ends":        {txn: window(recent, later), existing: cancelled(entitlements.StatusActive, future)},
		"no stored period end": {txn: window(recent, later),
			existing: &entitlements.Grant{Status: entitlements.StatusActive}},
		"lifetime": {txn: lifetimeLedgerTxn(), existing: cancelled(entitlements.StatusRevoked, past)},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := activate(tc.txn, tc.status)(tc.existing); got.AutoRenew != tc.want {
				t.Errorf("auto renew = %t, want %t", got.AutoRenew, tc.want)
			}
		})
	}
}

func TestActivate_ResubscribeKeepsHadTrial(t *testing.T) {
	t.Parallel()
	existing := existingGrant(entitlements.StatusExpired, func(g *entitlements.Grant) { g.AutoRenew, g.HadTrial = false, true })

	got := activate(ledgerTxn(ProductProMonthly), nil)(existing)

	if !got.AutoRenew || !got.HadTrial {
		t.Errorf("grant = %s", summary(got))
	}
}

func signedNotificationJSON(notifType, uuid string) string {
	return fmt.Sprintf(`{"notificationType":%q,"notificationUUID":%q,"signedDate":%d,"data":{"signedTransactionInfo":"INNER"}}`,
		notifType, uuid, ledgerSigned.UnixMilli())
}

func newLedgerProcessor(ledger *spyLedger) *processorTestDeps {
	d := newTestProcessor(testAllowedEnvs)
	d.processor = NewNotificationProcessor(d.verifier, d.byTxn, d.auth0, d.idempotency, testBundleID, testAllowedEnvs,
		d.notifier, slog.New(slog.DiscardHandler), WithShadow(ledger.shadow()))
	d.processor.now = func() time.Time { return testNow }
	d.verifier.results["hdr.OUTER.sig"] = signedNotificationJSON("SUBSCRIBED", "uuid-1")
	d.verifier.results["INNER"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())
	return d
}

func process(t *testing.T, d *processorTestDeps) {
	t.Helper()
	if _, err := d.processor.Process(context.Background(), "hdr.OUTER.sig"); err != nil {
		t.Fatalf("Process: %v", err)
	}
}

func onlyApply(t *testing.T, l *spyLedger) (string, entitlements.Change) {
	t.Helper()
	if len(l.applies) != 1 || len(l.applies[0].changes) != 1 || len(l.records) != 0 {
		t.Fatalf("applies = %+v, records = %+v", l.applies, l.records)
	}
	return l.applies[0].userID, l.applies[0].changes[0]
}

func TestProcess_ShadowWritesOneChange(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{}
	d := newLedgerProcessor(ledger)
	d.byTxn.profile = freshProfile(t)

	process(t, d)

	user, c := onlyApply(t, ledger)
	wantEvent := entitlements.Event{Source: entitlements.EventSourceApple, ExternalEventID: "uuid-1", EventType: "SUBSCRIBED"}
	if user != testUserID || c.Source != entitlements.SourceApple || c.ExternalID != "orig-1" || !c.EventAt.Equal(ledgerSigned) ||
		c.Reject || c.Mutate == nil || !reflect.DeepEqual(c.Event, wantEvent) {
		t.Errorf("user = %q, change = %+v", user, c)
	}
	if want := []entitlements.Source{entitlements.SourceApple, entitlements.SourceAppleLifetime}; !reflect.DeepEqual(ledger.ownerSources, want) {
		t.Errorf("owner sources = %v", ledger.ownerSources)
	}
}

func TestProcess_ShadowEventAtDefaultsToNow(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{}
	d := newLedgerProcessor(ledger)
	d.byTxn.profile = freshProfile(t)
	d.verifier.results["hdr.OUTER.sig"] = notificationJSON("SUBSCRIBED", "uuid-1", "INNER")

	process(t, d)

	if _, c := onlyApply(t, ledger); !c.EventAt.Equal(testNow) {
		t.Errorf("EventAt = %v", c.EventAt)
	}
}

func TestProcess_ShadowPrefersTheLedgerOwner(t *testing.T) {
	t.Parallel()
	for name, found := range map[string]bool{"old path finds another profile": true, "old path finds nobody": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ledger := &spyLedger{owners: map[string]string{"orig-1": "ledger-user"}}
			d := newLedgerProcessor(ledger)
			if found {
				d.byTxn.profile = freshProfile(t)
			}

			process(t, d)

			if user, _ := onlyApply(t, ledger); user != "ledger-user" {
				t.Errorf("user = %q", user)
			}
		})
	}
}

func TestProcess_ShadowRunsWhenTheProfileIsUnchanged(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{}
	d := newLedgerProcessor(ledger)
	d.byTxn.profile = freshProfile(t)
	d.verifier.results["hdr.OUTER.sig"] = signedNotificationJSON("PRICE_INCREASE", "uuid-1")

	process(t, d)

	if _, c := onlyApply(t, ledger); c.Mutate != nil {
		t.Error("want an audit-only change")
	}
	if d.byTxn.saved != nil {
		t.Error("profile saved")
	}
}

func TestProcess_ShadowRecordsWithoutAUser(t *testing.T) {
	t.Parallel()
	for env, want := range map[string]entitlements.Outcome{"Production": entitlements.OutcomeNoUser, "Sandbox": entitlements.OutcomeRejected} {
		t.Run(env, func(t *testing.T) {
			t.Parallel()
			ledger := &spyLedger{}
			d := newLedgerProcessor(ledger)
			d.verifier.results["INNER"] = txnJSONEnv(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs(), env)

			process(t, d)

			wantEvent := entitlements.Event{Source: entitlements.EventSourceApple, ExternalEventID: "uuid-1",
				EventType: "SUBSCRIBED", GrantExternalID: "orig-1", Outcome: want}
			if len(ledger.applies) != 0 || len(ledger.records) != 1 || !reflect.DeepEqual(ledger.records[0], wantEvent) {
				t.Errorf("applies = %+v, records = %+v", ledger.applies, ledger.records)
			}
		})
	}
}

func TestProcess_ShadowRejectsADisallowedEnvironment(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{}
	d := newLedgerProcessor(ledger)
	d.byTxn.profile = freshProfile(t)
	d.verifier.results["INNER"] = txnJSONEnv(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs(), "Sandbox")

	process(t, d)

	if _, c := onlyApply(t, ledger); !c.Reject || c.Mutate != nil {
		t.Errorf("change = %+v", c)
	}
}

func TestProcess_ShadowSkipsBundleMismatchAndDuplicates(t *testing.T) {
	t.Parallel()
	for name, arrange := range map[string]func(*processorTestDeps){
		"bundle": func(d *processorTestDeps) {
			d.verifier.results["INNER"] = txnJSON(ProductProMonthly, "com.example.other", "orig-1", futureExpiryMs())
		},
		"duplicate": func(d *processorTestDeps) { d.idempotency.processed["uuid-1"] = true },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ledger := &spyLedger{}
			d := newLedgerProcessor(ledger)
			d.byTxn.profile = freshProfile(t)
			arrange(d)

			process(t, d)

			if ledger.calls != 0 {
				t.Errorf("ledger calls = %d", ledger.calls)
			}
		})
	}
}

func TestProcess_ShadowSkipsAFailedSave(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{}
	d := newLedgerProcessor(ledger)
	d.byTxn.profile = freshProfile(t)
	d.byTxn.saveErr = errors.New("db down")

	if _, err := d.processor.Process(context.Background(), "hdr.OUTER.sig"); err == nil {
		t.Fatal("want error")
	}
	if len(ledger.applies) != 0 {
		t.Errorf("applies = %+v", ledger.applies)
	}
}

func TestProcess_ShadowWritesOnceAcrossAVersionConflict(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{}
	d := newLedgerProcessor(ledger)
	d.byTxn.profile = freshProfile(t)
	d.byTxn.beforeSave = func() {
		if d.byTxn.saveCalls == 1 {
			d.byTxn.concurrentWrite()
		}
	}

	process(t, d)

	onlyApply(t, ledger)
}

func TestProcess_ShadowWritesEvenWhenAuth0Fails(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{}
	d := newLedgerProcessor(ledger)
	d.byTxn.profile = freshProfile(t)
	d.auth0.err = errors.New("auth0 down")

	if _, err := d.processor.Process(context.Background(), "hdr.OUTER.sig"); err == nil {
		t.Fatal("want error")
	}
	onlyApply(t, ledger)
}

func TestProcess_LedgerFailureLeavesTheResultUnchanged(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{err: errors.New("ledger down")}
	d := newLedgerProcessor(ledger)
	d.byTxn.profile = freshProfile(t)
	off := newTestProcessor(testAllowedEnvs)
	off.byTxn.profile = freshProfile(t)
	off.verifier.results = d.verifier.results

	process(t, d)
	process(t, off)

	if !reflect.DeepEqual(d.byTxn.saved, off.byTxn.saved) || !reflect.DeepEqual(d.auth0.tiers, off.auth0.tiers) {
		t.Errorf("saved = %+v, want %+v", d.byTxn.saved, off.byTxn.saved)
	}
}

func TestProcess_ShadowGraceEndMatchesTheUsersRow(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{}
	d := newLedgerProcessor(ledger)
	d.byTxn.profile = freshProfile(t)
	graceEnd := testNow.AddDate(0, 0, 16)
	d.verifier.results["hdr.OUTER.sig"] = `{"notificationType":"DID_FAIL_TO_RENEW","subtype":"GRACE_PERIOD","notificationUUID":"uuid-1",` +
		`"data":{"signedTransactionInfo":"INNER","signedRenewalInfo":"RENEWAL"}}`
	d.verifier.results["RENEWAL"] = fmt.Sprintf(`{"autoRenewStatus":1,"gracePeriodExpiresDate":%d}`, graceEnd.UnixMilli())

	process(t, d)

	_, c := onlyApply(t, ledger)
	grant := c.Mutate(nil)
	if grant.GraceUntil == nil || !grant.GraceUntil.Equal(graceEnd) {
		t.Fatalf("GraceUntil = %v, want %v", grant.GraceUntil, graceEnd)
	}
	if d.byTxn.saved.GracePeriodExpiry == nil || !d.byTxn.saved.GracePeriodExpiry.Equal(*grant.GraceUntil) {
		t.Errorf("users row grace = %v, ledger = %v", d.byTxn.saved.GracePeriodExpiry, grant.GraceUntil)
	}
}

func newLedgerDeps(t *testing.T, ledger *spyLedger) *testDeps {
	t.Helper()
	d := newTestDeps()
	d.mux = http.NewServeMux()
	Routes(d.mux, d.verifier, d.byUser, d.byTxn, d.auth0, d.idempotency, testBundleID, testAllowedEnvs, d.notifier,
		func() time.Time { return testNow }, slog.New(slog.DiscardHandler), WithShadow(ledger.shadow()))
	d.byUser.profile = freshProfile(t)
	d.verifier.results["PRO"] = txnJSON(ProductProMonthly, testBundleID, "orig-1", futureExpiryMs())
	d.verifier.results["OLD"] = txnJSON(ProductProMonthly, testBundleID, "orig-old", pastExpiryMs())
	d.verifier.results["ODD"] = txnJSON("unknown", testBundleID, "orig-odd", pastExpiryMs())
	d.verifier.results["LIFE"] = lifetimeTxnJSON(ProductProLifetime, "life-1", 1)
	return d
}

const ledgerVerifyBody = `{"signedTransactions":["PRO","OLD","ODD","LIFE"]}`

func TestVerify_ShadowWritesEveryOriginalTransaction(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{}
	d := newLedgerDeps(t, ledger)

	verifyTier(t, d.serve(t, "/v1/subscriptions/verify", ledgerVerifyBody, true))

	if len(ledger.applies) != 1 || ledger.applies[0].userID != testUserID {
		t.Fatalf("applies = %+v", ledger.applies)
	}
	keys := make([]string, 0, 3)
	for _, c := range ledger.applies[0].changes {
		keys = append(keys, string(c.Source)+"/"+c.ExternalID)
	}
	if want := []string{"apple/orig-1", "apple/orig-old", "apple_lifetime/life-1"}; !reflect.DeepEqual(keys, want) {
		t.Errorf("keys = %v, want %v", keys, want)
	}
	if d.verifier.callCount != 4 {
		t.Errorf("verifications = %d, want 4", d.verifier.callCount)
	}
}

func TestVerify_ShadowSkipsARefusedRequest(t *testing.T) {
	t.Parallel()
	for name, arrange := range map[string]func(*testDeps){
		"bad signature": func(d *testDeps) { delete(d.verifier.results, "LIFE") },
		"save fails":    func(d *testDeps) { d.byUser.saveErr = errors.New("db down") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ledger := &spyLedger{}
			d := newLedgerDeps(t, ledger)
			arrange(d)

			if rec := d.serve(t, "/v1/subscriptions/verify", ledgerVerifyBody, true); rec.Code == http.StatusOK {
				t.Fatalf("status = %d", rec.Code)
			}
			if ledger.calls != 0 {
				t.Errorf("ledger calls = %d", ledger.calls)
			}
		})
	}
}

func TestVerify_ShadowWritesEvenWhenAuth0Fails(t *testing.T) {
	t.Parallel()
	ledger := &spyLedger{}
	d := newLedgerDeps(t, ledger)
	d.auth0.err = errors.New("auth0 down")

	if rec := d.serve(t, "/v1/subscriptions/verify", ledgerVerifyBody, true); rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if len(ledger.applies) != 1 {
		t.Errorf("applies = %+v", ledger.applies)
	}
}

func TestVerify_LedgerFailureLeavesTheResponseUnchanged(t *testing.T) {
	t.Parallel()
	d := newLedgerDeps(t, &spyLedger{err: errors.New("ledger down")})
	off := newTestDeps()
	off.byUser.profile = freshProfile(t)
	off.verifier.results = d.verifier.results

	got := d.serve(t, "/v1/subscriptions/verify", ledgerVerifyBody, true)
	want := off.serve(t, "/v1/subscriptions/verify", ledgerVerifyBody, true)

	if got.Code != want.Code || got.Body.String() != want.Body.String() {
		t.Errorf("response = %d %s, want %d %s", got.Code, got.Body, want.Code, want.Body)
	}
	if got, want := platform.DotNetTimePtr(d.byUser.saved.SubscriptionExpiry), platform.DotNetTimePtr(off.byUser.saved.SubscriptionExpiry); !reflect.DeepEqual(got, want) {
		t.Errorf("saved expiry = %v, want %v", got, want)
	}
}

func TestVerifyChanges_LapsedTransactionDuringGrace(t *testing.T) {
	t.Parallel()
	lapsed := ledgerTxn(ProductProMonthly)
	lapsed.ExpiresDate = testNow.Add(-time.Hour)
	trial, revoked := lapsed, lapsed
	trial.OfferDiscountType = OfferDiscountFreeTrial
	revoked.RevocationDate = ledgerOld
	until := func(at time.Time) func(*entitlements.Grant) {
		return func(g *entitlements.Grant) { g.GraceUntil = &at }
	}
	const kept = "grace Personal month end=2026-06-18 grace=2026-06-23 renew=true trial=false had="
	live := testNow.AddDate(0, 0, 10)
	for name, tc := range map[string]struct {
		txn      DecodedTransaction
		graceEnd time.Time
		want     string
	}{
		"live grace is kept": {lapsed, live, kept + "false reason="},
		"had trial is noted": {trial, live, kept + "true reason="},
		"grace ends now":     {lapsed, testNow, "expired Personal month end=2026-06-18 grace=- renew=true trial=false had=false reason="},
		"revocation wins":    {revoked, live, "revoked Personal month end=2026-06-18 grace=- renew=false trial=false had=false reason=refund"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			changes := verifyChanges([]DecodedTransaction{tc.txn}, testNow)
			got := changes[0].Mutate(existingGrant(entitlements.StatusGrace, until(tc.graceEnd)))
			if summary(got) != tc.want {
				t.Errorf("got  %s\nwant %s", summary(got), tc.want)
			}
		})
	}
}
