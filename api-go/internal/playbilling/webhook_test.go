package playbilling

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

const testPackage = "uk.example.app"

func (f *fakeLedger) Seen(_ context.Context, source entitlements.EventSource, id string) (bool, error) {
	seen := slices.ContainsFunc(f.events, func(e entitlements.Event) bool {
		return e.Source == source && e.ExternalEventID == id
	})
	return seen, f.err
}

type fakeVerifier struct {
	err    error
	tokens []string
}

func (f *fakeVerifier) verify(_ context.Context, token string) error {
	f.tokens = append(f.tokens, token)
	return f.err
}

type pushFixture struct {
	*fixture
	verifier *fakeVerifier
	logs     *strings.Builder
}

func newPushFixture(t *testing.T) *pushFixture {
	t.Helper()
	f := &pushFixture{fixture: newFixture(t, Config{PackageName: testPackage}), verifier: &fakeVerifier{}, logs: &strings.Builder{}}
	f.svc.push = f.verifier
	logger := slog.New(slog.NewTextHandler(f.logs, nil))
	f.svc.logger = logger
	f.mux = http.NewServeMux()
	Routes(f.mux, f.svc, logger)
	return f
}

func envelope(messageID, data string) string {
	return fmt.Sprintf(`{"message":{"data":%q,"messageId":%q,"attributes":{"new":"x"}},"subscription":"projects/p/subscriptions/s","other":1}`,
		base64.StdEncoding.EncodeToString([]byte(data)), messageID)
}

func note(body string) string {
	return `{"version":"1.0","packageName":"` + testPackage + `","eventTimeMillis":"1503349566168","added":{},` + body + `}`
}

func subNote(kind int, token string) string {
	return note(fmt.Sprintf(`"subscriptionNotification":{"version":"1.0","notificationType":%d,"purchaseToken":%q}`, kind, token))
}

func oneTimeNote(kind int, token string) string {
	return note(fmt.Sprintf(`"oneTimeProductNotification":{"notificationType":%d,"purchaseToken":%q,"sku":"s"}`, kind, token))
}

func voidedNote(productType int, token string) string {
	return note(fmt.Sprintf(`"voidedPurchaseNotification":{"purchaseToken":%q,"orderId":"GPA.secret-order","productType":%d,"refundType":1}`, token, productType))
}

func refundReviewNote(pending string) string {
	return note(fmt.Sprintf(`"pendingRefundReviewNotification":{"pendingRefundToken":%q,"orderId":"GPA.secret-order","refundReason":7,"obfuscatedAccountId":%q}`, pending, userToken))
}

func (f *pushFixture) send(authorization, body string) int {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/webhooks/googleplay", strings.NewReader(body))
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec.Code
}

func (f *pushFixture) push(messageID, data string) int {
	return f.send("Bearer oidc-secret", envelope(messageID, data))
}

func (f *pushFixture) message(id string) (entitlements.Event, bool) {
	i := slices.IndexFunc(f.ledger.events, func(e entitlements.Event) bool { return e.ExternalEventID == id })
	if i < 0 {
		return entitlements.Event{}, false
	}
	return f.ledger.events[i], true
}

func (f *pushFixture) recordedLast(t *testing.T, id string, outcome entitlements.Outcome) entitlements.Event {
	t.Helper()
	if len(f.ledger.events) == 0 {
		t.Fatal("no events")
	}
	e := f.ledger.events[len(f.ledger.events)-1]
	if e.ExternalEventID != id || e.Source != entitlements.EventSourceGoogle || e.Outcome != outcome {
		t.Fatalf("last event = %+v, want %s %s", e, id, outcome)
	}
	return e
}

func TestWebhook_Authentication(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		header string
		err    error
		want   int
	}{
		"missing":          {"", nil, http.StatusUnauthorized},
		"not bearer":       {"Basic abc", nil, http.StatusUnauthorized},
		"empty bearer":     {"Bearer ", nil, http.StatusUnauthorized},
		"refused":          {"Bearer oidc-secret", errors.New("claims of oidc-secret"), http.StatusUnauthorized},
		"keys unavailable": {"Bearer oidc-secret", fmt.Errorf("%w: status 500", errPushKeysUnavailable), http.StatusInternalServerError},
		"lower case":       {"bearer oidc-secret", nil, http.StatusNoContent},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newPushFixture(t)
			f.verifier.err = tc.err
			f.play.subs["tok"] = activeSub(ProductPro, "monthly")

			got := f.send(tc.header, envelope("m1", subNote(4, "tok")))

			if got != tc.want {
				t.Fatalf("status = %d, want %d", got, tc.want)
			}
			if tc.want != http.StatusNoContent && (len(f.play.calls) != 0 || len(f.ledger.events) != 0) {
				t.Errorf("work was done: %v %v", f.play.calls, f.ledger.events)
			}
			if strings.Contains(f.logs.String(), "oidc-secret") {
				t.Errorf("logs hold the token: %s", f.logs)
			}
		})
	}
}

func TestWebhook_OffAnswers503(t *testing.T) {
	t.Parallel()
	mux := http.NewServeMux()
	Routes(mux, nil, slog.New(slog.DiscardHandler))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/v1/webhooks/googleplay", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Errorf("status = %d", rec.Code)
	}
}

func TestWebhook_SubscriptionNotificationAppliesWhateverTheType(t *testing.T) {
	t.Parallel()
	for _, kind := range []int{1, 2, 4, 13, 99} {
		f := newPushFixture(t)
		f.play.subs["tok"] = activeSub(ProductPro, "monthly")

		if got := f.push("m1", subNote(kind, "tok")); got != http.StatusNoContent {
			t.Fatalf("type %d: %d", kind, got)
		}

		e := f.recordedLast(t, "m1", entitlements.OutcomeApplied)
		if e.UserID != userID || e.EventType != fmt.Sprintf("subscription_notification_%d", kind) {
			t.Errorf("type %d: event = %+v", kind, e)
		}
		if f.ledger.grant("tok").Status != entitlements.StatusActive || len(f.play.did("ack")) != 1 {
			t.Errorf("type %d: grant = %+v, calls = %v", kind, f.ledger.grant("tok"), f.play.calls)
		}
	}
}

func TestWebhook_NotificationTypeCanBeAString(t *testing.T) {
	t.Parallel()
	f := newPushFixture(t)
	f.play.subs["tok"] = activeSub(ProductPro, "monthly")

	got := f.push("m1", note(`"subscriptionNotification":{"notificationType":"4","purchaseToken":"tok"}`))

	if got != http.StatusNoContent || f.ledger.grant("tok").Status != entitlements.StatusActive {
		t.Errorf("status = %d, grant = %+v", got, f.ledger.grant("tok"))
	}
}

func TestWebhook_DuplicateMessageDoesNothing(t *testing.T) {
	t.Parallel()
	f := newPushFixture(t)
	f.play.subs["tok"] = activeSub(ProductPro, "monthly")
	f.push("m1", subNote(4, "tok"))
	calls, events := len(f.play.calls), len(f.ledger.events)

	got := f.push("m1", subNote(4, "tok"))

	if got != http.StatusNoContent || len(f.play.calls) != calls || len(f.ledger.events) != events {
		t.Errorf("status = %d, calls = %v", got, f.play.calls)
	}
}

func revokedSub(state string) Subscription {
	s := activeSub(ProductPro, "monthly")
	s.State, s.AckPending, s.Items[0].ExpiryTime = state, false, testNow.Add(-time.Minute)
	return s
}

func TestWebhook_TakenBack(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		data   string
		reason entitlements.RevokeReason
	}{
		"revoked type":        {subNote(12, "tok"), entitlements.RevokeRevoke},
		"voided subscription": {voidedNote(1, "tok"), entitlements.RevokeRefund},
		"plain expiry":        {subNote(13, "tok"), ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newPushFixture(t)
			f.play.subs["tok"] = activeSub(ProductPro, "monthly")
			f.push("m1", subNote(4, "tok"))
			f.play.subs["tok"] = revokedSub(stateExpired)

			if got := f.push("m2", tc.data); got != http.StatusNoContent {
				t.Fatalf("status = %d", got)
			}

			g := f.ledger.grant("tok")
			if g.RevokeReason != tc.reason || (g.Status == entitlements.StatusRevoked) != (tc.reason != "") {
				t.Errorf("grant = %s %s", g.Status, g.RevokeReason)
			}
		})
	}
}

func TestWebhook_VoidedOrderLeavesALiveSubscription(t *testing.T) {
	t.Parallel()
	f := newPushFixture(t)
	f.play.subs["tok"] = activeSub(ProductPro, "monthly")
	f.push("m1", subNote(4, "tok"))

	got := f.push("m2", voidedNote(1, "tok"))

	g := f.ledger.grant("tok")
	if got != http.StatusNoContent || g.Status != entitlements.StatusActive || g.RevokeReason != "" {
		t.Errorf("status = %d, grant = %+v", got, g)
	}
	if e := f.recordedLast(t, "m2", entitlements.OutcomeApplied); e.EventType != "voided_purchase_1" {
		t.Errorf("event = %+v", e)
	}
}

func TestWebhook_Lifetime(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		data   func(string) string
		reason entitlements.RevokeReason
	}{
		"cancelled": {func(tok string) string { return oneTimeNote(2, tok) }, entitlements.RevokeRevoke},
		"voided":    {func(tok string) string { return voidedNote(2, tok) }, entitlements.RevokeRefund},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newPushFixture(t)
			f.play.products["life"] = boughtLifetime()
			if got := f.push("m1", oneTimeNote(1, "life")); got != http.StatusNoContent {
				t.Fatalf("status = %d", got)
			}
			if f.ledger.grant("life").Status != entitlements.StatusActive || len(f.play.did("ack")) != 1 {
				t.Fatalf("grant = %+v", f.ledger.grant("life"))
			}
			p := boughtLifetime()
			p.State, p.AckPending = purchaseCancelled, false
			f.play.products["life"] = p

			f.push("m2", tc.data("life"))

			if g := f.ledger.grant("life"); g.Status != entitlements.StatusRevoked || g.RevokeReason != tc.reason {
				t.Errorf("grant = %s %s", g.Status, g.RevokeReason)
			}
		})
	}
}

func TestWebhook_UnknownOneTimeTypeApplies(t *testing.T) {
	t.Parallel()
	f := newPushFixture(t)
	f.play.products["life"] = boughtLifetime()

	if got := f.push("m1", oneTimeNote(42, "life")); got != http.StatusNoContent || f.ledger.grant("life").Status != entitlements.StatusActive {
		t.Errorf("status = %d, grant = %+v", got, f.ledger.grant("life"))
	}
}

func TestWebhook_IgnoredKinds(t *testing.T) {
	t.Parallel()
	for name, data := range map[string]string{
		"rewarded":            oneTimeNote(3, "life"),
		"unknown kind":        note(`"somethingNewNotification":{"purchaseToken":"x"}`),
		"unknown voided type": voidedNote(9, "tok"),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newPushFixture(t)

			if got := f.push("m1", data); got != http.StatusNoContent {
				t.Fatalf("status = %d", got)
			}

			f.recordedLast(t, "m1", entitlements.OutcomeIgnored)
			if len(f.play.calls) != 0 || len(f.notify.alerts) != 0 {
				t.Errorf("calls = %v, alerts = %v", f.play.calls, f.notify.alerts)
			}
		})
	}
}

func TestWebhook_TestNotification(t *testing.T) {
	t.Parallel()
	f := newPushFixture(t)

	got := f.push("m1", note(`"testNotification":{"version":"1.0"}`))

	if got != http.StatusNoContent || len(f.ledger.events) != 0 || len(f.notify.alerts) != 0 {
		t.Errorf("status = %d, events = %v", got, f.ledger.events)
	}
	if !strings.Contains(f.logs.String(), "test notification") || strings.Contains(f.logs.String(), "1503349566168") {
		t.Errorf("logs = %s", f.logs)
	}
}

func TestWebhook_RefundReviewAlertsOncePerRequest(t *testing.T) {
	t.Parallel()
	f := newPushFixture(t)

	for _, id := range []string{"m1", "m2"} {
		if got := f.push(id, refundReviewNote("pending-secret")); got != http.StatusNoContent {
			t.Fatalf("status = %d", got)
		}
	}

	if !slices.Equal(f.notify.alerts, []subscriptionevents.AlertKind{subscriptionevents.AlertChargebackReview}) {
		t.Errorf("alerts = %v", f.notify.alerts)
	}
	if len(f.play.calls) != 0 {
		t.Errorf("calls = %v", f.play.calls)
	}
	stored := fmt.Sprintf("%+v", f.ledger.events) + f.logs.String()
	for _, secret := range []string{"pending-secret", "secret-order", userToken} {
		if strings.Contains(stored, secret) {
			t.Errorf("%q was kept: %s", secret, stored)
		}
	}
}

func TestWebhook_Unusable(t *testing.T) {
	t.Parallel()
	data := subNote(4, "tok")
	for name, tc := range map[string]struct{ body, id string }{
		"not json":          {"{", ""},
		"no message id":     {envelope("", data), ""},
		"no data":           {`{"message":{"messageId":"m1"}}`, "m1"},
		"bad base64":        {`{"message":{"messageId":"m1","data":"%%%"}}`, "m1"},
		"data not json":     {envelope("m1", "nonsense"), "m1"},
		"wrong package":     {envelope("m1", strings.Replace(data, testPackage, "uk.other", 1)), "m1"},
		"no token":          {envelope("m1", subNote(4, "")), "m1"},
		"no lifetime":       {envelope("m1", oneTimeNote(1, "")), "m1"},
		"no voided token":   {envelope("m1", voidedNote(1, "")), "m1"},
		"no refund token":   {envelope("m1", refundReviewNote("")), "m1"},
		"over one mebibyte": {envelope("m1", strings.Repeat("x", 1<<20)), ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newPushFixture(t)

			if got := f.send("Bearer t", tc.body); got != http.StatusNoContent {
				t.Fatalf("status = %d", got)
			}

			e := f.recordedLast(t, tc.id, entitlements.OutcomeRejected)
			if e.EventType != "notification_rejected" || len(f.play.calls) != 0 {
				t.Errorf("event = %+v, calls = %v", e, f.play.calls)
			}
			if !slices.Equal(f.notify.alerts, []subscriptionevents.AlertKind{subscriptionevents.AlertRejected}) {
				t.Errorf("alerts = %v", f.notify.alerts)
			}
		})
	}
}

func TestWebhook_Rejections(t *testing.T) {
	t.Parallel()
	test := activeSub(ProductPro, "monthly")
	test.Test = true
	for name, tc := range map[string]struct {
		sub    *Subscription
		err    error
		alerts int
	}{
		"missing":         {nil, nil, 1},
		"refused":         {nil, ErrRejected, 1},
		"test purchase":   {&test, nil, 0},
		"unknown product": {new(activeSub("uk.other", "monthly")), nil, 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newPushFixture(t)
			if tc.sub != nil {
				f.play.subs["tok"] = *tc.sub
			}
			f.play.failOn["get tok"] = tc.err

			for _, id := range []string{"m1", "m2"} {
				if got := f.push(id, subNote(2, "tok")); got != http.StatusNoContent {
					t.Fatalf("status = %d", got)
				}
				f.recordedLast(t, id, entitlements.OutcomeRejected)
			}

			if len(f.notify.alerts) != tc.alerts || len(f.ledger.grants) != 0 || len(f.play.did("ack")) != 0 {
				t.Errorf("alerts = %v, grants = %v", f.notify.alerts, f.ledger.grants)
			}
		})
	}
}

func TestWebhook_NoOwner(t *testing.T) {
	t.Parallel()
	f := newPushFixture(t)
	s := activeSub(ProductPro, "monthly")
	s.AccountID = ""
	f.play.subs["tok"] = s

	if got := f.push("m1", subNote(4, "tok")); got != http.StatusNoContent {
		t.Fatalf("status = %d", got)
	}

	f.recordedLast(t, "m1", entitlements.OutcomeNoUser)
	if len(f.play.did("ack")) != 0 || len(f.notify.alerts) != 1 {
		t.Errorf("calls = %v, alerts = %v", f.play.calls, f.notify.alerts)
	}
}

func TestWebhook_FailuresAreRetried(t *testing.T) {
	t.Parallel()
	for name, fail := range map[string]func(*pushFixture){
		"google": func(f *pushFixture) { f.play.failOn["get tok"] = ErrUnavailable },
		"acknowledge": func(f *pushFixture) {
			f.play.failOn["ack "+ProductPro+" tok"] = ErrUnavailable
		},
		"auth0":    func(f *pushFixture) { f.auth0.err = errors.New("auth0 down") },
		"database": func(f *pushFixture) { f.ledger.err = errors.New("database down") },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newPushFixture(t)
			f.play.subs["tok"] = activeSub(ProductPro, "monthly")
			fail(f)

			got := f.push("m1", subNote(4, "tok"))

			if _, ok := f.message("m1"); got != http.StatusInternalServerError || ok {
				t.Errorf("status = %d, recorded = %v", got, ok)
			}
		})
	}
}

func TestWebhook_LogsNothingFromTheMessage(t *testing.T) {
	t.Parallel()
	f := newPushFixture(t)
	f.play.failOn["get purchase-secret"] = ErrUnavailable

	f.push("m1", subNote(4, "purchase-secret"))
	f.send("Bearer oidc-secret", "purchase-secret")

	logs := f.logs.String()
	for _, secret := range []string{"purchase-secret", "oidc-secret"} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs hold %q: %s", secret, logs)
		}
	}
}
