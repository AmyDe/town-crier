package billing

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

func (f *fixture) addGoogle(source entitlements.Source, externalID string, change func(*entitlements.Grant)) {
	f.addGrant(source, externalID, func(g *entitlements.Grant) {
		if source == entitlements.SourceGoogleLifetime {
			g.BillingInterval, g.PeriodEnd, g.AutoRenew = entitlements.IntervalLifetime, nil, false
		}
		change(g)
	})
}

// idleGoogle is every state of a Google Play grant that must not count as
// covering the user.
var idleGoogle = map[string]func(*entitlements.Grant){
	"on hold or paused": func(g *entitlements.Grant) { g.Status = entitlements.StatusExpired },
	"cancelled":         func(g *entitlements.Grant) { g.AutoRenew = false },
	"expired": func(g *entitlements.Grant) {
		g.Status, g.AutoRenew = entitlements.StatusExpired, false
	},
	"revoked": func(g *entitlements.Grant) {
		g.Status, g.RevokeReason = entitlements.StatusRevoked, entitlements.RevokeRefund
	},
	"past its leeway": func(g *entitlements.Grant) {
		end := testNow.Add(-2 * day)
		g.PeriodEnd = &end
	},
}

func TestSettleOverlap_AGooglePurchaseCancelsAndRefundsStripe(t *testing.T) {
	t.Parallel()
	for _, google := range []entitlements.Source{entitlements.SourceGoogle, entitlements.SourceGoogleLifetime} {
		t.Run(string(google), func(t *testing.T) {
			t.Parallel()
			f := overlapping(t)
			f.addGoogle(google, "token_1", func(*entitlements.Grant) {})

			for range 2 {
				if err := f.svc.SettleOverlap(context.Background(), userID); err != nil {
					t.Fatal(err)
				}
			}

			if got := f.stripe.did("refund"); !slices.Equal(got, []string{"refund pi_1 332"}) {
				t.Errorf("refunds = %v", got)
			}
			if got := f.stripe.subs["sub_1"].CancelComment; got != "tc:overlap_google" {
				t.Errorf("cancel comment = %q", got)
			}
			g := f.ledger.grant("sub_1")
			if g.Status != entitlements.StatusRevoked || g.RevokeReason != entitlements.RevokeOverlapGoogle {
				t.Errorf("grant = %s %s", g.Status, g.RevokeReason)
			}
			if got := f.detail("overlap_refund"); got != `{"reason":"overlap_google","refundPence":332}` {
				t.Errorf("detail = %s", got)
			}
			if !slices.Equal(f.notify.alerts, []subscriptionevents.AlertKind{subscriptionevents.AlertOverlapCancelled}) {
				t.Errorf("alerts = %v", f.notify.alerts)
			}
			if f.ledger.grant("token_1").Status != entitlements.StatusActive {
				t.Error("the Google grant changed")
			}
		})
	}
}

func TestSettleOverlap_AppleTakesPrecedenceOverGoogle(t *testing.T) {
	t.Parallel()
	f := overlapping(t)
	f.addGoogle(entitlements.SourceGoogle, "token_1", func(*entitlements.Grant) {})
	f.addGrant(entitlements.SourceApple, "apple_1", func(*entitlements.Grant) {})

	if err := f.svc.SettleOverlap(context.Background(), userID); err != nil {
		t.Fatal(err)
	}

	if got := f.ledger.grant("sub_1").RevokeReason; got != entitlements.RevokeOverlapApple {
		t.Errorf("reason = %s", got)
	}
}

func TestSettleOverlap_AGoogleGrantThatDoesNotCoverNeverCancelsStripe(t *testing.T) {
	t.Parallel()
	for name, change := range idleGoogle {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := overlapping(t)
			f.addGoogle(entitlements.SourceGoogle, "token_1", change)

			if err := f.svc.SettleOverlap(context.Background(), userID); err != nil {
				t.Fatal(err)
			}
			if _, _, err := f.svc.Reconcile(context.Background()); err != nil {
				t.Fatal(err)
			}

			if got := append(f.stripe.did("cancel"), f.stripe.did("refund")...); len(got) != 0 {
				t.Errorf("stripe calls = %v", got)
			}
		})
	}
}

func TestSettleOverlap_AStripeLifetimeWithGoogleIsAlertedOnce(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.addGrant(entitlements.SourceStripeLifetime, "pi_life", func(*entitlements.Grant) {})
	f.addGoogle(entitlements.SourceGoogle, "token_1", func(*entitlements.Grant) {})

	for range 2 {
		if err := f.svc.SettleOverlap(context.Background(), userID); err != nil {
			t.Fatal(err)
		}
	}

	if len(f.stripe.calls) != 0 {
		t.Errorf("stripe calls = %v", f.stripe.calls)
	}
	if !slices.Equal(f.notify.alerts, []subscriptionevents.AlertKind{subscriptionevents.AlertOverlapLifetime}) {
		t.Errorf("alerts = %v", f.notify.alerts)
	}
}

func TestApplySubscription_FinishesAGoogleOverlapThatBillingStarted(t *testing.T) {
	t.Parallel()
	f := overlapping(t)
	s := f.stripe.subs["sub_1"]
	s.Status, s.CancelComment, s.EndedAt = "canceled", "tc:overlap_google", testNow
	f.stripe.subs["sub_1"] = s

	if _, err := f.svc.ApplySubscription(context.Background(), "sub_1", Origin{entitlements.EventSourceStripe, "deleted"}); err != nil {
		t.Fatal(err)
	}

	if got := f.ledger.grant("sub_1").RevokeReason; got != entitlements.RevokeOverlapGoogle {
		t.Errorf("reason = %s", got)
	}
}

func TestCheckout_RefusesAUserCoveredByGooglePlay(t *testing.T) {
	t.Parallel()
	for _, google := range []entitlements.Source{entitlements.SourceGoogle, entitlements.SourceGoogleLifetime} {
		t.Run(string(google), func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.addGoogle(google, "token_1", func(*entitlements.Grant) {})

			status, body, _ := f.checkout(PlanProMonthly)

			if status != http.StatusConflict || body.Code != "already_subscribed" || body.Source != string(google) {
				t.Errorf("got %d %+v", status, body)
			}
			if len(f.stripe.calls) != 0 {
				t.Errorf("stripe calls = %v", f.stripe.calls)
			}
		})
	}
}

func TestCheckout_AllowsAUserWhoseGoogleGrantDoesNotCover(t *testing.T) {
	t.Parallel()
	for name, change := range idleGoogle {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			f.addGoogle(entitlements.SourceGoogle, "token_1", change)

			if status, body, _ := f.checkout(PlanProMonthly); status != http.StatusOK {
				t.Errorf("got %d %+v", status, body)
			}
		})
	}
}

func TestStatus_PlayAvailable(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		opts []RouteOption
		want string
	}{
		"default":  {nil, ""},
		"play off": {[]RouteOption{WithPlayAvailable(false)}, ""},
		"play on":  {[]RouteOption{WithPlayAvailable(true)}, "true"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newFixture(t)
			for _, svc := range []*Service{f.svc, nil} {
				mux := http.NewServeMux()
				Routes(mux, svc, f.svc.logger, tc.opts...)
				rec := serve(mux, http.MethodGet, "/v1/billing/status", "", nil)

				var body map[string]json.RawMessage
				if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
					t.Fatal(err)
				}
				if got := strings.TrimSpace(string(body["playAvailable"])); got != tc.want {
					t.Errorf("playAvailable = %q, want %q (%s)", got, tc.want, rec.Body)
				}
			}
		})
	}
}
