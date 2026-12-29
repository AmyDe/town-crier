//go:build integration

package ledgerbackfill

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

// A former Apple user keeps the transaction id on the users row. A purchase in
// another store must never turn that into a live Apple grant.
func TestIntegration_Seeder_AFormerAppleUserGetsNoPhantomGrant(t *testing.T) {
	for _, tc := range []struct {
		source  entitlements.Source
		product string
	}{
		{entitlements.SourceGoogle, "play_pro_monthly"},
		{entitlements.SourceStripe, "pro_monthly"},
	} {
		t.Run(string(tc.source), func(t *testing.T) {
			ctx := context.Background()
			f := newBackfillFixture(t)
			f.seed("u1", func(p *profiles.UserProfile) { p.LinkOriginalTransactionID("old-apple") })
			clock := func() time.Time { return now }
			service := entitlements.NewService(f.pool, slog.New(slog.DiscardHandler), clock,
				entitlements.WithSeeder(Seeder(f.codes, clock)))

			for _, end := range []time.Time{future, future.AddDate(0, 1, 0)} {
				_, err := service.Write(ctx, "u1", func(entitlements.Cache, []entitlements.Grant) ([]entitlements.Change, error) {
					return []entitlements.Change{{
						Source: tc.source, ExternalID: "ext-1", EventAt: now,
						Mutate: func(*entitlements.Grant) *entitlements.Grant {
							return &entitlements.Grant{Tier: entitlements.TierPro, ProductID: tc.product,
								BillingInterval: entitlements.IntervalMonth, Status: entitlements.StatusActive,
								PeriodEnd: &end, AutoRenew: true}
						},
						Event: entitlements.Event{Source: entitlements.EventSourceReconcile, EventType: "renewal"},
					}}, nil
				})
				if err != nil {
					t.Fatal(err)
				}
			}

			requireRows(t, "grants", f.grants(), "u1 "+string(tc.source)+" ext-1 Pro active")
		})
	}
}
