//go:build integration

package entitlements_test

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/ledgerbackfill"
	"github.com/AmyDe/town-crier/api-go/internal/offercodes"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

// A row written in primary mode must serve the users-row writers and readers as
// it is, so that the mode can be switched back without repairing data.
func TestIntegration_PrimaryRowsSurviveRollback(t *testing.T) {
	ctx := context.Background()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users", "subscription_grants", "subscription_events", "offer_codes", "offer_code_redemptions")
	now := time.Now().UTC().Truncate(time.Microsecond)
	logger := slog.New(slog.DiscardHandler)
	users := profiles.NewPostgresStore(pool)
	admin := profiles.NewPostgresAdminStore(pool)
	svc := entitlements.NewService(pool, logger, func() time.Time { return now },
		entitlements.WithSeeder(ledgerbackfill.Seeder(offercodes.NewPostgresStore(pool, logger), func() time.Time { return now })))

	month, past, grace := now.AddDate(0, 1, 0), now.Add(-time.Hour), now.AddDate(0, 0, 7)
	grant := func(source entitlements.Source, id string, g entitlements.Grant) entitlements.Change {
		return entitlements.Change{Source: source, ExternalID: id, EventAt: now,
			Mutate: func(*entitlements.Grant) *entitlements.Grant { return &g },
			Event:  entitlements.Event{Source: entitlements.EventSourceApple, EventType: "test"}}
	}
	apple := func(id string) entitlements.Change {
		return grant(entitlements.SourceApple, id, entitlements.Grant{Tier: entitlements.TierPro, ProductID: "uk.towncrierapp.pro.annual",
			BillingInterval: entitlements.IntervalYear, Status: entitlements.StatusActive, PeriodEnd: &month, AutoRenew: true})
	}
	lifetime := func(id string) entitlements.Change {
		return grant(entitlements.SourceAppleLifetime, id, entitlements.Grant{Tier: entitlements.TierPro,
			BillingInterval: entitlements.IntervalLifetime, Status: entitlements.StatusActive, PurchasedAt: &past})
	}
	newUser := func(userID string) *profiles.UserProfile {
		t.Helper()
		p, err := profiles.NewProfile(userID, "", now)
		if err != nil {
			t.Fatal(err)
		}
		if err := users.Save(ctx, p); err != nil {
			t.Fatal(err)
		}
		return p
	}
	write := func(userID string, changes ...entitlements.Change) *profiles.UserProfile {
		t.Helper()
		if _, err := svc.Write(ctx, userID, func(entitlements.Cache, []entitlements.Grant) ([]entitlements.Change, error) {
			return changes, nil
		}); err != nil {
			t.Fatal(err)
		}
		p, err := users.Get(ctx, userID)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	requireTier := func(p *profiles.UserProfile, at time.Time, want profiles.SubscriptionTier) {
		t.Helper()
		if got := p.EffectiveTier(at); got != want {
			t.Errorf("%s: effective tier = %s, want %s (%+v)", p.UserID, got, want, p)
		}
	}
	requireFoundBy := func(transactionID, userID string) {
		t.Helper()
		p, err := admin.GetByOriginalTransactionID(ctx, transactionID)
		if err != nil || p.UserID != userID {
			t.Errorf("lookup of %s = %v, %v", transactionID, p, err)
		}
	}

	stale := newUser("apple")
	p := write("apple", apple("o-apple"))
	requireTier(p, now, profiles.TierPro)
	requireTier(p, month.Add(time.Second), profiles.TierFree)
	requireFoundBy("o-apple", "apple")
	if p.SubscriptionAutoRenew == nil || !*p.SubscriptionAutoRenew || p.SubscriptionProductID == nil {
		t.Errorf("apple row = %+v", p)
	}
	stale.UpdatePreferences(profiles.DefaultPreferences())
	if err := users.Save(ctx, stale); !errors.Is(err, platform.ErrCASPreconditionFailed) {
		t.Errorf("a save read before the ledger write = %v, want a version conflict", err)
	}
	p.ExpireSubscription()
	if err := users.Save(ctx, p); err != nil {
		t.Errorf("old writer: %v", err)
	}

	newUser("life")
	p = write("life", lifetime("o-life"))
	requireTier(p, now.AddDate(50, 0, 0), profiles.TierPro)
	requireFoundBy("o-life", "life")
	p.RevokeLifetime()
	requireTier(p, now, profiles.TierFree)

	newUser("both")
	write("both", apple("o-both"))
	p = write("both", lifetime("o-both-life"))
	requireFoundBy("o-both", "both")
	requireFoundBy("o-both-life", "both")
	p.RevokeLifetime()
	requireTier(p, now, profiles.TierPro)
	requireTier(p, month.Add(time.Second), profiles.TierFree)

	newUser("offer")
	p = write("offer", grant(entitlements.SourceOfferCode, "c:offer",
		entitlements.Grant{Tier: entitlements.TierPersonal, Status: entitlements.StatusActive, PeriodEnd: &month}))
	requireTier(p, now, profiles.TierPersonal)
	requireTier(p, month.Add(time.Second), profiles.TierFree)
	if p.SubscriptionProductID != nil || p.SubscriptionAutoRenew != nil || p.OriginalTransactionID != nil {
		t.Errorf("offer row = %+v", p)
	}

	newUser("admin")
	forever := profiles.AdminGrantExpiry
	p = write("admin", grant(entitlements.SourceAdmin, "a-1",
		entitlements.Grant{Tier: entitlements.TierPro, Status: entitlements.StatusActive, PeriodEnd: &forever}))
	requireTier(p, now.AddDate(20, 0, 0), profiles.TierPro)

	newUser("grace")
	p = write("grace", grant(entitlements.SourceApple, "o-grace", entitlements.Grant{Tier: entitlements.TierPro,
		ProductID: "uk.towncrierapp.pro.monthly", BillingInterval: entitlements.IntervalMonth,
		Status: entitlements.StatusGrace, PeriodEnd: &past, GraceUntil: &grace}))
	requireTier(p, now, profiles.TierPro)
	requireTier(p, grace.Add(time.Second), profiles.TierFree)
	if p.GracePeriodExpiry == nil || p.OriginalTransactionID == nil {
		t.Errorf("grace row = %+v", p)
	}

	// A paying user the backfill never reached keeps the access the row gives.
	missed := newUser("missed")
	missed.ActivateAppStoreSubscription(profiles.TierPro, month, "uk.towncrierapp.pro.monthly", false)
	missed.LinkOriginalTransactionID("o-missed")
	if err := users.Save(ctx, missed); err != nil {
		t.Fatal(err)
	}
	p = write("missed", grant(entitlements.SourceOfferCode, "c:missed",
		entitlements.Grant{Tier: entitlements.TierPersonal, Status: entitlements.StatusActive, PeriodEnd: &month}))
	requireTier(p, now, profiles.TierPro)
	requireFoundBy("o-missed", "missed")
}

func TestIntegration_StripeWritesDoNotSeedALapsedAppleSubscription(t *testing.T) {
	ctx := context.Background()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users", "subscription_grants", "subscription_events", "offer_codes", "offer_code_redemptions")
	now := time.Now().UTC().Truncate(time.Microsecond)
	clock := func() time.Time { return now }
	logger := slog.New(slog.DiscardHandler)
	users := profiles.NewPostgresStore(pool)
	svc := entitlements.NewService(pool, logger, clock,
		entitlements.WithSeeder(ledgerbackfill.Seeder(offercodes.NewPostgresStore(pool, logger), clock)))

	lapsed, err := profiles.NewProfile("returning", "", now)
	if err != nil {
		t.Fatal(err)
	}
	lapsed.LinkOriginalTransactionID("o-lapsed")
	if err := users.Save(ctx, lapsed); err != nil {
		t.Fatal(err)
	}

	var res entitlements.WriteResult
	for i, event := range []string{"purchase", "renewal"} {
		at, end := now.Add(time.Duration(i)*time.Second), now.AddDate(0, i+1, 0)
		res, err = svc.Write(ctx, "returning", func(entitlements.Cache, []entitlements.Grant) ([]entitlements.Change, error) {
			return []entitlements.Change{{Source: entitlements.SourceStripe, ExternalID: "sub_1", EventAt: at,
				Mutate: func(*entitlements.Grant) *entitlements.Grant {
					return &entitlements.Grant{Tier: entitlements.TierPro, ProductID: "pro_monthly",
						BillingInterval: entitlements.IntervalMonth, Status: entitlements.StatusActive, PeriodEnd: &end, AutoRenew: true}
				},
				Event: entitlements.Event{Source: entitlements.EventSourceStripe, EventType: event}}}, nil
		})
		if err != nil {
			t.Fatalf("%s: %v", event, err)
		}
	}

	if len(res.Grants) != 1 || res.Grants[0].Source != entitlements.SourceStripe {
		t.Errorf("grants = %+v, want only the stripe grant", res.Grants)
	}
	p, err := users.Get(ctx, "returning")
	if err != nil {
		t.Fatal(err)
	}
	if p.SubscriptionProductID == nil || *p.SubscriptionProductID != "pro_monthly" ||
		p.OriginalTransactionID == nil || *p.OriginalTransactionID != "o-lapsed" {
		t.Errorf("users row = %+v", p)
	}
}
