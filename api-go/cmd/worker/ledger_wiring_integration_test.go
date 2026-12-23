//go:build integration

package main

import (
	"context"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

func TestIntegration_WorkerWiring_SubscriptionLedger(t *testing.T) {
	ctx := context.Background()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users", "subscription_grants", "subscription_events")
	st := newStores(pool, discardLogger())
	seedLapsed := func(userID string) {
		t.Helper()
		p, err := profiles.NewProfile(userID, "", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		p.ActivateSubscription(profiles.TierPro, time.Now().Add(-time.Hour))
		if err := st.profile.Save(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	sweep := func(mode platform.LedgerMode) {
		t.Helper()
		st.shadow = buildShadow(mode, pool, discardLogger())
		st.primary = buildPrimaryLedger(mode, pool, st, discardLogger())
		if _, err := buildSweep(platform.Config{}, st, discardLogger()).cycle.Run(ctx); err != nil {
			t.Fatal(err)
		}
	}
	events := func() []string {
		return queryStrings(t, pool, "SELECT source || ' ' || event_type FROM subscription_events ORDER BY id")
	}

	seedLapsed("auth0|off")
	sweep(platform.LedgerModeOff)
	if got := events(); len(got) != 0 {
		t.Fatalf("off mode wrote %v", got)
	}

	seedLapsed("auth0|shadow")
	sweep(platform.LedgerModeShadow)
	if got := events(); len(got) != 1 || got[0] != "reconcile subscription_sweep" {
		t.Fatalf("shadow mode wrote %v", got)
	}

	seedLapsed("auth0|backfill")
	if _, grants, err := buildLedgerBackfill(pool, st, discardLogger()).Run(ctx); err != nil || grants != 1 {
		t.Fatalf("backfill = %d grants, %v", grants, err)
	}

	seedLapsed("auth0|primary")
	if _, err := pool.Exec(ctx, `INSERT INTO subscription_grants (user_id, source, external_id, tier, status, period_end, last_event_at, created_at, updated_at)
		VALUES ('auth0|primary', 'offer_code', 'c:auth0|primary', 'Personal', 'active', now() + interval '1 day', now(), now(), now())`); err != nil {
		t.Fatal(err)
	}
	sweep(platform.LedgerModePrimary)
	if got := queryStrings(t, pool, "SELECT tier FROM users WHERE user_id = 'auth0|primary'"); len(got) != 1 || got[0] != "Personal" {
		t.Fatalf("primary sweep left tier %v, want Personal", got)
	}
}
