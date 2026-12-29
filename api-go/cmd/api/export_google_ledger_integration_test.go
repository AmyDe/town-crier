//go:build integration

package main

import (
	"context"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

func TestSubscriptionLedgerExport_IncludesGooglePlayGrantsAndEvents(t *testing.T) {
	ctx := context.Background()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "subscription_grants", "subscription_events")
	store := entitlements.NewPostgresStore()
	at := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	for source, externalID := range map[entitlements.Source]string{
		entitlements.SourceGoogle: "token-sub", entitlements.SourceGoogleLifetime: "token-life",
	} {
		if _, err := store.Upsert(ctx, pool, entitlements.Grant{
			UserID: "u1", Source: source, ExternalID: externalID, Tier: entitlements.TierPro,
			Status: entitlements.StatusActive, LastEventAt: at,
		}); err != nil {
			t.Fatal(err)
		}
	}
	if err := store.AppendEvent(ctx, pool, entitlements.Event{
		UserID: "u1", Source: entitlements.EventSourceGoogle, EventType: "rtdn",
		GrantExternalID: "token-sub", Outcome: entitlements.OutcomeApplied, OccurredAt: at,
	}); err != nil {
		t.Fatal(err)
	}
	reader := subscriptionLedgerExportReader{store: store, db: pool}

	grants, err := reader.SubscriptionGrantsByUser(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	events, err := reader.SubscriptionEventsByUser(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}

	got := map[string]string{}
	for _, g := range grants {
		got[g.Source] = g.ExternalID
	}
	if len(got) != 2 || got["google"] != "token-sub" || got["google_lifetime"] != "token-life" {
		t.Errorf("grants = %v", got)
	}
	if len(events) != 1 || events[0].Source != "google" {
		t.Errorf("events = %+v", events)
	}
}
