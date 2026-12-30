package subscriptions

import (
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

const (
	autoRenewOff = `{"autoRenewStatus":0}`
	autoRenewOn  = `{"autoRenewStatus":1}`
)

func sentEvents(calls []notifyCall) []subscriptionevents.EventType {
	var out []subscriptionevents.EventType
	for _, c := range calls {
		if typ, ok := subscriptionevents.Classify(c.before, c.after); ok {
			out = append(out, typ)
		}
	}
	return out
}

// newSubscriber returns deps whose webhook and verify paths share one profile.
func newSubscriber(t *testing.T, inTrial bool) *testDeps {
	t.Helper()
	d := newTestDeps()
	p := freshProfile(t)
	p.ActivateAppStoreSubscription(profiles.TierPro, testNow.AddDate(0, 1, 0), ProductProAnnual, inTrial)
	p.LinkOriginalTransactionID("orig-1")
	p.SetAutoRenew(true)
	d.byTxn.profile, d.byUser.profile = p, p
	d.verifier.results["INNER"] = txnJSON(ProductProAnnual, testBundleID, "orig-1", futureExpiryMs())
	if inTrial {
		d.verifier.results["INNER"] = trialTxnJSON(ProductProAnnual, futureExpiryMs())
	}
	return d
}

func deliverNotification(t *testing.T, d *testDeps, notifType, uuid, renewal string) {
	t.Helper()
	d.verifier.results["RENEWAL"] = renewal
	d.verifier.results["hdr.OUTER.sig"] = notificationWithRenewalJSON(notifType, uuid)
	rec := d.serve(t, "/v1/webhooks/appstore", `{"signedPayload":"hdr.OUTER.sig"}`, false)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s status = %d", notifType, rec.Code)
	}
}

func verifySubscription(t *testing.T, d *testDeps) {
	t.Helper()
	rec := d.serve(t, "/v1/subscriptions/verify", `{"signedTransaction":"INNER"}`, true)
	if rec.Code != http.StatusOK {
		t.Fatalf("verify status = %d", rec.Code)
	}
}

func TestRenewalEvents_TrialCancelledThenResumed(t *testing.T) {
	t.Parallel()
	d := newSubscriber(t, true)

	deliverNotification(t, d, "DID_CHANGE_RENEWAL_STATUS", "uuid-off", autoRenewOff)
	deliverNotification(t, d, "DID_CHANGE_RENEWAL_STATUS", "uuid-off-again", autoRenewOff)
	deliverNotification(t, d, "DID_CHANGE_RENEWAL_STATUS", "uuid-on", autoRenewOn)

	want := []subscriptionevents.EventType{subscriptionevents.EventRenewalCancelled, subscriptionevents.EventRenewalResumed}
	if got := sentEvents(d.notifier.calls); !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	if !d.notifier.calls[0].after.InTrial {
		t.Error("cancelled event is not marked as a trial")
	}
}

func TestRenewalEvents_VerifyOfACancelledSubscriptionSendsNothing(t *testing.T) {
	t.Parallel()
	d := newSubscriber(t, false)
	d.byUser.profile.SetAutoRenew(false)

	verifySubscription(t, d)

	if got := sentEvents(d.notifier.calls); len(got) != 0 {
		t.Errorf("events = %v, want none", got)
	}
}

func TestRenewalEvents_ExpiryThenResubscribe(t *testing.T) {
	t.Parallel()
	d := newSubscriber(t, false)

	deliverNotification(t, d, "DID_CHANGE_RENEWAL_STATUS", "uuid-off", autoRenewOff)
	deliverNotification(t, d, "EXPIRED", "uuid-expired", autoRenewOff)

	want := []subscriptionevents.EventType{
		subscriptionevents.EventRenewalCancelled,
		subscriptionevents.EventRevertedToFree,
		subscriptionevents.EventPaidStarted,
	}
	if got := sentEvents(d.notifier.calls); !slices.Equal(got, want[:2]) {
		t.Fatalf("events = %v, want %v", got, want[:2])
	}

	verifySubscription(t, d)
	deliverNotification(t, d, "SUBSCRIBED", "uuid-again", autoRenewOn)

	if got := sentEvents(d.notifier.calls); !slices.Equal(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
}

func TestRenewalEvents_PrimaryLedgerCancel(t *testing.T) {
	t.Parallel()
	end := testNow.AddDate(0, 1, 0)
	ledger := &fakeLedger{grants: []entitlements.Grant{{Source: entitlements.SourceApple, ExternalID: "orig-1",
		Tier: entitlements.TierPro, ProductID: ProductProAnnual, BillingInterval: entitlements.IntervalYear,
		Status: entitlements.StatusActive, PeriodEnd: &end, AutoRenew: true, InTrial: true}}}
	ledger.cache = entitlements.Project(entitlements.Cache{}, ledger.grants, testNow)
	d := newPrimaryProcessor(t, ledger, "DID_CHANGE_RENEWAL_STATUS")
	d.verifier.results["RENEWAL"] = autoRenewOff
	d.verifier.results["hdr.OUTER.sig"] = renewalStatusJSON("uuid-off")

	process(t, d)

	want := []subscriptionevents.EventType{subscriptionevents.EventRenewalCancelled}
	if got := sentEvents(d.notifier.calls); !slices.Equal(got, want) {
		t.Fatalf("events = %v, want %v", got, want)
	}
	if !d.notifier.calls[0].after.InTrial {
		t.Error("cancelled event is not marked as a trial")
	}
}

func TestRenewalEvents_PrimaryLedgerExpiryThenResubscribe(t *testing.T) {
	t.Parallel()
	lapsed := testNow.AddDate(0, 0, -1)
	ledger := &fakeLedger{grants: []entitlements.Grant{{Source: entitlements.SourceApple, ExternalID: "orig-1",
		Tier: entitlements.TierPro, ProductID: ProductProAnnual, BillingInterval: entitlements.IntervalYear,
		Status: entitlements.StatusActive, PeriodEnd: &lapsed, AutoRenew: true}}}
	ledger.cache = entitlements.Project(entitlements.Cache{}, ledger.grants, lapsed.Add(-time.Hour))
	d := usePrimaryHandler(t, ledger)
	d.byTxn.profile = d.byUser.profile
	d.verifier.results["INNER"] = txnJSON(ProductProAnnual, testBundleID, "orig-1", futureExpiryMs())

	deliverNotification(t, d, "DID_CHANGE_RENEWAL_STATUS", "uuid-off", autoRenewOff)
	deliverNotification(t, d, "EXPIRED", "uuid-expired", autoRenewOff)
	verifySubscription(t, d)

	if got := ledger.cache.SubscriptionAutoRenew; got == nil || !*got {
		t.Errorf("auto renew after verify = %v, want true", got)
	}

	deliverNotification(t, d, "SUBSCRIBED", "uuid-again", autoRenewOn)

	want := []subscriptionevents.EventType{
		subscriptionevents.EventRenewalCancelled,
		subscriptionevents.EventRevertedToFree,
		subscriptionevents.EventPaidStarted,
	}
	if got := sentEvents(d.notifier.calls); !slices.Equal(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
}
