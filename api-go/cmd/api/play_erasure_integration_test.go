//go:build integration

package main

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

func TestIntegration_APIBillingErasersCoverGooglePlay(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users", "subscription_grants", "subscription_events")
	ctx := context.Background()
	store := profiles.NewPostgresStore(pool)
	p, err := profiles.NewProfile("u1", "u1@example.com", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, p); err != nil {
		t.Fatal(err)
	}
	erasers := billingErasers(platform.Config{}, store, entitlements.NewService(pool, slog.New(slog.DiscardHandler), time.Now))

	if err := erasers.EraseBilling(ctx, "u1"); err != nil {
		t.Fatalf("a user with no Google grant: %v", err)
	}
	end := time.Now().Add(time.Hour)
	if _, err := entitlements.NewPostgresStore().Upsert(ctx, pool, entitlements.Grant{
		UserID: "u1", Source: entitlements.SourceGoogle, ExternalID: "tok", Tier: entitlements.TierPro,
		BillingInterval: entitlements.IntervalMonth, Status: entitlements.StatusActive, PeriodEnd: &end,
		AutoRenew: true, LastEventAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	if err := erasers.EraseBilling(ctx, "u1"); err == nil || !strings.Contains(err.Error(), "PLAY_SERVICE_ACCOUNT_JSON") {
		t.Errorf("a live Google grant without credentials = %v", err)
	}
}
