package subscriptionevents

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

func TestSnapshotOf_StripePlans(t *testing.T) {
	t.Parallel()
	str := func(s string) *string { return &s }
	for name, tc := range map[string]struct {
		profile profiles.UserProfile
		want    Plan
	}{
		"stripe lifetime has no apple id": {profiles.UserProfile{Tier: profiles.TierPro, LifetimeTier: profiles.TierPro}, PlanLifetime},
		"stripe annual":                   {profiles.UserProfile{Tier: profiles.TierPro, SubscriptionProductID: str("pro_annual")}, PlanAnnual},
		"stripe monthly":                  {profiles.UserProfile{Tier: profiles.TierPersonal, SubscriptionProductID: str("personal_monthly")}, PlanMonthly},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if got := SnapshotOf(&tc.profile).Plan; got != tc.want {
				t.Errorf("plan = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestComputeTotals_CountsAStripeTrial(t *testing.T) {
	t.Parallel()
	product := "pro_monthly"
	got := ComputeTotals(1, []*profiles.UserProfile{{Tier: profiles.TierPro, SubscriptionProductID: &product, SubscriptionInTrial: true}}, time.Now())
	if got.InTrial != 1 || got.Paying != 0 {
		t.Errorf("inTrial = %d, paying = %d, want 1 and 0", got.InTrial, got.Paying)
	}
}

func TestNotifier_AlertIsAnonymousAndAdditive(t *testing.T) {
	t.Parallel()
	bodies := make(chan []byte, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies <- b
	}))
	t.Cleanup(srv.Close)
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	n := NewNotifier(&fakeTotals{}, []Webhook{{URL: srv.URL}}, srv.Client(), slog.New(slog.DiscardHandler), func() time.Time { return now })

	n.Alert(context.Background(), AlertDispute, SourceStripe)
	n.Wait()

	var got Payload
	if err := json.Unmarshal(<-bodies, &got); err != nil {
		t.Fatal(err)
	}
	if got.SchemaVersion != SchemaVersion || got.Event.Type != EventBillingAlert || got.Event.Alert != AlertDispute || got.Event.Source != SourceStripe {
		t.Errorf("payload = %+v", got)
	}
}
