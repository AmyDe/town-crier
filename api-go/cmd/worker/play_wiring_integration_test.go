//go:build integration

package main

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/erasure"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

func TestDormantDeleters_BillingCoversGooglePlay(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users", "subscription_grants", "subscription_events")
	ctx := context.Background()
	st := newStores(pool, discardLogger())
	for _, id := range []string{"free", "google"} {
		p, err := profiles.NewProfile(id, id+"@example.com", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if err := st.profile.Save(ctx, p); err != nil {
			t.Fatal(err)
		}
	}
	end := time.Now().Add(time.Hour)
	if _, err := entitlements.NewPostgresStore().Upsert(ctx, pool, entitlements.Grant{
		UserID: "google", Source: entitlements.SourceGoogle, ExternalID: "tok", Tier: entitlements.TierPro,
		BillingInterval: entitlements.IntervalMonth, Status: entitlements.StatusActive, PeriodEnd: &end,
		AutoRenew: true, LastEventAt: time.Now(),
	}); err != nil {
		t.Fatal(err)
	}
	deleters := dormantDeleters(platform.Config{}, st, discardLogger())

	if err := erasure.Cascade(ctx, "free", deleters); err != nil {
		t.Errorf("a user with no Google grant: %v", err)
	}
	err := erasure.Cascade(ctx, "google", deleters)
	if err == nil || !strings.Contains(err.Error(), "PLAY_SERVICE_ACCOUNT_JSON") {
		t.Errorf("a live Google grant without credentials = %v", err)
	}
	if _, err := st.profile.Get(ctx, "google"); err != nil {
		t.Errorf("the account did not stay: %v", err)
	}
}
