//go:build integration

package billing

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

func TestSettleOverlap_GooglePurchaseAgainstTheRealLedger(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users", "subscription_grants", "subscription_events")
	ctx := context.Background()
	users := profiles.NewPostgresStore(pool)
	p, err := profiles.NewProfile(userID, "a@example.com", testNow)
	if err != nil {
		t.Fatal(err)
	}
	if err := users.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.DiscardHandler)
	now := func() time.Time { return testNow }
	ledger := entitlements.NewService(pool, logger, now)
	f := overlapping(t)
	f.svc = NewService(f.stripe, ledger, users, f.auth0, f.notify, f.svc.cfg, now, logger)
	end := testNow.Add(20 * day)
	for source, externalID := range map[entitlements.Source]string{
		entitlements.SourceStripe: "sub_1", entitlements.SourceGoogle: "token_1",
	} {
		if _, err := ledger.Write(ctx, userID, changes(entitlements.Change{
			Source: source, ExternalID: externalID, EventAt: testNow,
			Mutate: func(*entitlements.Grant) *entitlements.Grant {
				return &entitlements.Grant{Tier: entitlements.TierPro, BillingInterval: entitlements.IntervalMonth,
					Status: entitlements.StatusActive, PeriodEnd: &end, AutoRenew: true}
			},
			Event: entitlements.Event{Source: entitlements.EventSourceGoogle, EventType: "seed"},
		})); err != nil {
			t.Fatal(err)
		}
	}

	if err := f.svc.SettleOverlap(ctx, userID); err != nil {
		t.Fatal(err)
	}

	var status, reason string
	if err := pool.QueryRow(ctx, "SELECT status, revoke_reason FROM subscription_grants WHERE source = 'stripe'").Scan(&status, &reason); err != nil {
		t.Fatal(err)
	}
	if status != "revoked" || reason != "overlap_google" {
		t.Errorf("stripe grant = %s %s", status, reason)
	}
}
