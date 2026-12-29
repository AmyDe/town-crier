//go:build integration

package entitlements

import (
	"context"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

func TestPostgresStore_GoogleDueForReconcile(t *testing.T) {
	store, pool := newIntStore(t)
	ctx := context.Background()
	in := func(d time.Duration) *time.Time { return ptr(intNow.Add(d)) }
	old := in(-30 * 24 * time.Hour)
	add := func(source Source, externalID string, status Status, autoRenew bool, end, purchased *time.Time) {
		t.Helper()
		g := intGrant("u-"+externalID, source, externalID, func(g *Grant) {
			g.Status, g.AutoRenew, g.PeriodEnd, g.PurchasedAt = status, autoRenew, end, purchased
			if source == SourceGoogleLifetime || source == SourceAppleLifetime {
				g.BillingInterval = IntervalLifetime
			}
		})
		if _, err := store.Upsert(ctx, pool, g); err != nil {
			t.Fatal(err)
		}
	}
	add(SourceGoogle, "due_soon", StatusActive, true, in(24*time.Hour), old)
	add(SourceGoogle, "overdue", StatusActive, false, in(-2*time.Hour), old)
	add(SourceGoogle, "grace", StatusGrace, true, in(time.Hour), old)
	add(SourceGoogle, "on_hold_or_paused", StatusExpired, true, in(-10*24*time.Hour), old)
	add(SourceGoogle, "too_far", StatusActive, true, in(72*time.Hour), old)
	add(SourceGoogle, "finished", StatusExpired, false, in(-time.Hour), old)
	add(SourceGoogle, "revoked_old", StatusRevoked, false, in(time.Hour), old)
	add(SourceGoogle, "new_purchase", StatusActive, true, in(30*24*time.Hour), in(-3*24*time.Hour))
	add(SourceGoogle, "new_cancelled", StatusActive, false, in(30*24*time.Hour), in(-time.Hour))
	add(SourceGoogle, "new_revoked", StatusRevoked, false, in(30*24*time.Hour), in(-time.Hour))
	add(SourceGoogle, "new_finished", StatusExpired, false, in(30*24*time.Hour), in(-time.Hour))
	add(SourceGoogle, "five_days_old", StatusActive, true, in(30*24*time.Hour), in(-5*24*time.Hour))
	add(SourceGoogleLifetime, "new_lifetime", StatusActive, false, nil, in(-time.Hour))
	add(SourceGoogleLifetime, "old_lifetime", StatusActive, false, nil, old)
	add(SourceStripe, "stripe_due", StatusActive, true, in(time.Hour), in(-time.Hour))
	add(SourceApple, "apple_due", StatusActive, true, in(time.Hour), in(-time.Hour))

	got, err := store.GoogleDueForReconcile(ctx, pool, intNow, 48*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(got))
	for _, g := range got {
		ids = append(ids, g.ExternalID)
	}
	slices.Sort(ids)
	want := []string{"due_soon", "grace", "new_cancelled", "new_lifetime", "new_purchase", "on_hold_or_paused", "overdue"}
	if !slices.Equal(ids, want) {
		t.Errorf("due = %v, want %v", ids, want)
	}
}

func TestPostgresStore_GoogleAndStripeOverlapCandidates(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "subscription_grants")
	ctx := context.Background()
	store := NewPostgresStore()
	now := time.Now().UTC()
	add := func(user string, source Source, externalID string, status Status) {
		t.Helper()
		if _, err := store.Upsert(ctx, pool, Grant{
			UserID: user, Source: source, ExternalID: externalID, Tier: TierPro, Status: status, LastEventAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	add("g-apple", SourceGoogle, "t1", StatusActive)
	add("g-apple", SourceApple, "o1", StatusActive)
	add("g-applelife", SourceGoogleLifetime, "t2", StatusActive)
	add("g-applelife", SourceAppleLifetime, "o2", StatusActive)
	add("g-stripe", SourceGoogle, "t3", StatusGrace)
	add("g-stripe", SourceStripe, "s3", StatusActive)
	add("g-stripelife", SourceGoogleLifetime, "t4", StatusActive)
	add("g-stripelife", SourceStripeLifetime, "p4", StatusActive)
	add("g-only", SourceGoogle, "t5", StatusActive)
	add("g-only", SourceGoogleLifetime, "t6", StatusActive)
	add("g-offer", SourceGoogle, "t7", StatusActive)
	add("g-offer", SourceOfferCode, "c7", StatusActive)
	add("g-ended", SourceGoogle, "t8", StatusExpired)
	add("g-ended", SourceApple, "o8", StatusActive)
	add("apple-ended", SourceGoogle, "t9", StatusActive)
	add("apple-ended", SourceApple, "o9", StatusRevoked)

	got, err := store.GoogleOverlapCandidates(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"g-apple", "g-applelife", "g-stripe", "g-stripelife"}; !slices.Equal(got, want) {
		t.Errorf("google candidates = %v, want %v", got, want)
	}
	got, err = store.StripeOverlapCandidates(ctx, pool)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"g-stripe"}; !slices.Equal(got, want) {
		t.Errorf("stripe candidates = %v, want %v", got, want)
	}

	service := NewService(pool, slog.New(slog.DiscardHandler), func() time.Time { return now })
	if users, err := service.GoogleOverlapCandidates(ctx); err != nil || len(users) != 4 {
		t.Errorf("service candidates = %v, %v", users, err)
	}
	if _, err := service.GoogleDueForReconcile(ctx, time.Hour); err != nil {
		t.Errorf("service due: %v", err)
	}
}

func TestPostgresStore_ByUsersReturnsLiveStripeAndGoogleGrants(t *testing.T) {
	store, pool := newIntStore(t)
	ctx := context.Background()
	for _, g := range []Grant{
		intGrant("u1", SourceGoogle, "g1", nil),
		intGrant("u1", SourceGoogleLifetime, "g2", func(g *Grant) { g.BillingInterval, g.PeriodEnd = IntervalLifetime, nil }),
		intGrant("u1", SourceStripe, "s1", nil),
		intGrant("u1", SourceApple, "a1", nil),
		intGrant("u2", SourceGoogle, "g3", func(g *Grant) { g.Status = StatusExpired }),
		intGrant("u3", SourceGoogle, "g4", nil),
	} {
		if _, err := store.Upsert(ctx, pool, g); err != nil {
			t.Fatal(err)
		}
	}
	got, err := store.StoreGrantsByUsers(ctx, pool, []string{"u1", "u2"})
	if err != nil {
		t.Fatal(err)
	}
	ids := make([]string, 0, len(got))
	for _, g := range got {
		ids = append(ids, g.ExternalID)
	}
	if want := []string{"g1", "g2", "s1"}; !slices.Equal(ids, want) {
		t.Errorf("grants = %v, want %v", ids, want)
	}
}

func TestPostgresStore_GoogleOverlapCandidatesWithinGoogle(t *testing.T) {
	store, pool := newIntStore(t)
	ctx := context.Background()
	lifetime := func(g *Grant) { g.BillingInterval, g.PeriodEnd, g.AutoRenew = IntervalLifetime, nil, false }
	add := func(user string, source Source, id string, edit func(*Grant)) {
		t.Helper()
		if _, err := store.Upsert(ctx, pool, intGrant(user, source, id, edit)); err != nil {
			t.Fatal(err)
		}
	}
	add("sub-under-life", SourceGoogleLifetime, "a1", lifetime)
	add("sub-under-life", SourceGoogle, "a2", func(g *Grant) { g.AutoRenew = true })
	add("held-under-life", SourceGoogleLifetime, "b1", lifetime)
	add("held-under-life", SourceGoogle, "b2", func(g *Grant) { g.Status, g.AutoRenew = StatusExpired, true })
	add("two-lives", SourceGoogleLifetime, "c1", lifetime)
	add("two-lives", SourceGoogleLifetime, "c2", lifetime)
	add("stopped", SourceGoogleLifetime, "d1", lifetime)
	add("stopped", SourceGoogle, "d2", func(g *Grant) { g.AutoRenew = false })
	add("revoked-sub", SourceGoogleLifetime, "e1", lifetime)
	add("revoked-sub", SourceGoogle, "e2", func(g *Grant) { g.Status, g.AutoRenew = StatusRevoked, true })
	add("revoked-life", SourceGoogleLifetime, "f1", func(g *Grant) { lifetime(g); g.Status = StatusRevoked })
	add("revoked-life", SourceGoogle, "f2", func(g *Grant) { g.AutoRenew = true })
	add("one-life", SourceGoogleLifetime, "g1", lifetime)
	add("two-subs", SourceGoogle, "h1", func(g *Grant) { g.AutoRenew = true })
	add("two-subs", SourceGoogle, "h2", func(g *Grant) { g.AutoRenew = true })
	add("apple-lives", SourceAppleLifetime, "i1", lifetime)
	add("apple-lives", SourceStripeLifetime, "i2", lifetime)

	got, err := store.GoogleOverlapCandidates(ctx, pool)

	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"held-under-life", "sub-under-life", "two-lives"}; !slices.Equal(got, want) {
		t.Errorf("candidates = %v, want %v", got, want)
	}
}
