//go:build integration

package playbilling

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

func newPushFlow(t *testing.T) *flow {
	t.Helper()
	f := newFlow(t)
	f.svc.cfg.PackageName = testPackage
	f.svc.push = &fakeVerifier{}
	return f
}

func (f *flow) push(messageID, data string) int {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost,
		"/v1/webhooks/googleplay", strings.NewReader(envelope(messageID, data)))
	req.Header.Set("Authorization", "Bearer t")
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, req)
	return rec.Code
}

func (f *flow) deliver(t *testing.T, messageID, data string) {
	t.Helper()
	f.advance(time.Minute)
	if got := f.push(messageID, data); got != http.StatusNoContent {
		t.Fatalf("%s: status = %d", messageID, got)
	}
}

func (f *flow) messages(t *testing.T, messageID string) int {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM subscription_events WHERE source = 'google' AND external_event_id = $1`, messageID)
}

func TestPlayWebhookFlow_DuplicateMessage(t *testing.T) {
	f := newPushFlow(t)
	f.play.subs["tok"] = f.sub(userID, ProductPro)
	f.deliver(t, "m1", subNote(4, "tok"))
	calls := len(f.play.calls)
	events := f.count(t, `SELECT count(*) FROM subscription_events`)

	f.deliver(t, "m1", subNote(4, "tok"))

	if len(f.play.calls) != calls || f.count(t, `SELECT count(*) FROM subscription_events`) != events {
		t.Errorf("calls = %v", f.play.calls)
	}
	if f.messages(t, "m1") != 1 || f.tier(t, userID) != "Pro" {
		t.Errorf("messages = %d, tier = %s", f.messages(t, "m1"), f.tier(t, userID))
	}
}

func TestPlayWebhookFlow_RedeliveryAfterFailedAcknowledge(t *testing.T) {
	f := newPushFlow(t)
	f.play.subs["tok"] = f.sub(userID, ProductPro)
	f.play.failOn["ack "+ProductPro+" tok"] = ErrUnavailable

	if got := f.push("m1", subNote(4, "tok")); got != http.StatusInternalServerError {
		t.Fatalf("status = %d", got)
	}
	if f.messages(t, "m1") != 0 || f.tier(t, userID) != "Pro" {
		t.Fatalf("messages = %d, tier = %s", f.messages(t, "m1"), f.tier(t, userID))
	}
	delete(f.play.failOn, "ack "+ProductPro+" tok")

	f.deliver(t, "m1", subNote(4, "tok"))

	if f.messages(t, "m1") != 1 || f.play.subs["tok"].AckPending {
		t.Errorf("messages = %d, calls = %v", f.messages(t, "m1"), f.play.calls)
	}
}

func TestPlayWebhookFlow_Unattributed(t *testing.T) {
	f := newPushFlow(t)
	s := activeSub(ProductPro, "monthly")
	s.AccountID = ""
	f.play.subs["tok"] = s

	f.deliver(t, "m1", subNote(4, "tok"))

	if n := f.count(t, `SELECT count(*) FROM subscription_events WHERE external_event_id = 'm1' AND outcome = 'no_user'`); n != 1 {
		t.Errorf("no_user messages = %d", n)
	}
	if f.count(t, `SELECT count(*) FROM subscription_grants`) != 0 || len(f.play.did("ack")) != 0 {
		t.Errorf("calls = %v", f.play.calls)
	}
}

func TestPlayWebhookFlow_RevokedAndVoided(t *testing.T) {
	f := newPushFlow(t)
	f.play.subs["tok"] = f.sub(userID, ProductPro)
	f.deliver(t, "m1", subNote(4, "tok"))

	f.deliver(t, "m2", voidedNote(1, "tok"))

	if st, reason, _ := f.grant(t, entitlements.SourceGoogle, "tok"); st != "active" || reason != "" || f.tier(t, userID) != "Pro" {
		t.Fatalf("voided order: %s %s %s", st, reason, f.tier(t, userID))
	}

	over := f.sub(userID, ProductPro)
	over.State, over.Items[0].ExpiryTime = stateExpired, testNow
	f.play.subs["tok"] = over
	f.deliver(t, "m3", subNote(12, "tok"))

	if st, reason, _ := f.grant(t, entitlements.SourceGoogle, "tok"); st != "revoked" || reason != "revoke" || f.tier(t, userID) != "Free" {
		t.Errorf("revoked: %s %s %s", st, reason, f.tier(t, userID))
	}
}

func TestPlayWebhookFlow_RenewalEvents(t *testing.T) {
	f := newPushFlow(t)
	s := f.sub(userID, ProductPro)
	f.play.subs["tok"] = s
	f.deliver(t, "m1", subNote(4, "tok"))
	f.notify.changes = nil

	cancelled := s
	cancelled.State, cancelled.AckPending = stateCanceled, false
	cancelled.Items = slices.Clone(s.Items)
	cancelled.Items[0].AutoRenew = false
	f.play.subs["tok"] = cancelled
	f.deliver(t, "m2", subNote(3, "tok"))

	s.AckPending = false
	f.play.subs["tok"] = s
	f.deliver(t, "m3", subNote(7, "tok"))

	source := string(subscriptionevents.SourceGooglePlay)
	if len(f.notify.changes) != 2 ||
		!strings.HasPrefix(f.notify.changes[0], source+" renewal_cancelled ") ||
		!strings.HasPrefix(f.notify.changes[1], source+" renewal_resumed ") {
		t.Errorf("changes = %v", f.notify.changes)
	}
}

func TestPlayWebhookFlow_WithVerifyAtOnce(t *testing.T) {
	f := newPushFlow(t)
	f.play.subs["tok"] = f.sub(userID, ProductPro)

	var wg sync.WaitGroup
	wg.Go(func() {
		if got := f.push("m1", subNote(4, "tok")); got != http.StatusNoContent {
			t.Errorf("webhook = %d", got)
		}
	})
	wg.Go(func() {
		if rec := serve(f.mux, userID, purchases(ProductPro, "tok")); rec.Code != http.StatusOK {
			t.Errorf("verify = %d", rec.Code)
		}
	})
	wg.Wait()

	if n := f.count(t, `SELECT count(*) FROM subscription_grants WHERE user_id = $1 AND status = 'active'`, userID); n != 1 {
		t.Errorf("grants = %d", n)
	}
	if f.messages(t, "m1") != 1 || f.tier(t, userID) != "Pro" || f.play.subs["tok"].AckPending {
		t.Errorf("messages = %d, tier = %s", f.messages(t, "m1"), f.tier(t, userID))
	}
}
