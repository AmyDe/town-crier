//go:build integration

package profiles

import (
	"context"
	"errors"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
	"github.com/jackc/pgx/v5/pgxpool"
)

func exclusionFixture(t *testing.T) (*pgxpool.Pool, *PostgresStore, *PostgresAdminStore) {
	t.Helper()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users", "watch_zones", "stats_excluded_domains", "subscription_grants")
	return pool, NewPostgresStore(pool), NewPostgresAdminStore(pool)
}

func seedUserWithEmail(t *testing.T, store *PostgresStore, id, email string, tier SubscriptionTier) {
	t.Helper()
	p, err := NewProfile(id, email, time.Date(2026, 6, 26, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatalf("NewProfile %s: %v", id, err)
	}
	p.Tier = tier
	if err := store.Save(context.Background(), p); err != nil {
		t.Fatalf("Save %s: %v", id, err)
	}
}

func seedZone(t *testing.T, pool *pgxpool.Pool, userID, name string) {
	t.Helper()
	_, err := pool.Exec(context.Background(),
		`INSERT INTO watch_zones (id, user_id, name, location, radius_metres)
		 VALUES (gen_random_uuid(), $1, $2, ST_SetSRID(ST_MakePoint(-0.1, 51.5), 4326)::geography, 1000)`, userID, name)
	if err != nil {
		t.Fatalf("seed zone: %v", err)
	}
}

func sorted(ids []string) []string {
	out := append([]string(nil), ids...)
	sort.Strings(out)
	return out
}

func TestExclusion_DomainMatchIsExactAndCaseInsensitive(t *testing.T) {
	_, store, admin := exclusionFixture(t)
	ctx := context.Background()
	seedUserWithEmail(t, store, "u-exact", "A@Test.Example.com", TierFree)
	seedUserWithEmail(t, store, "u-sub", "a@sub.test.example.com", TierFree)
	seedUserWithEmail(t, store, "u-suffix", "a@nottest.example.com", TierFree)
	seedUserWithEmail(t, store, "u-local", "test.example.com@other.example.org", TierFree)
	seedUserWithEmail(t, store, "u-null", "", TierFree)
	if err := admin.AddExcludedDomain(ctx, "test.example.com"); err != nil {
		t.Fatalf("AddExcludedDomain: %v", err)
	}

	got, err := admin.ExcludedUserIDs(ctx)
	if err != nil {
		t.Fatalf("ExcludedUserIDs: %v", err)
	}
	if want := []string{"u-exact"}; !reflect.DeepEqual(got, want) {
		t.Errorf("excluded = %v, want %v", got, want)
	}
}

func TestExclusion_FlagAppliesWithNullEmail(t *testing.T) {
	_, store, admin := exclusionFixture(t)
	ctx := context.Background()
	seedUserWithEmail(t, store, "u-null", "", TierFree)
	seedUserWithEmail(t, store, "u-real", "real@example.org", TierFree)

	if _, err := admin.SetExcludeFromStats(ctx, "u-null", true); err != nil {
		t.Fatalf("SetExcludeFromStats: %v", err)
	}
	got, _ := admin.ExcludedUserIDs(ctx)
	if want := []string{"u-null"}; !reflect.DeepEqual(got, want) {
		t.Errorf("excluded = %v, want %v", got, want)
	}
	among, err := admin.ExcludedAmong(ctx, []string{"u-null", "u-real"})
	if err != nil {
		t.Fatalf("ExcludedAmong: %v", err)
	}
	if !among["u-null"] || among["u-real"] {
		t.Errorf("ExcludedAmong = %v", among)
	}
}

func TestSetExcludeFromStats_UnknownUserAndReturnsEmail(t *testing.T) {
	_, store, admin := exclusionFixture(t)
	ctx := context.Background()
	if _, err := admin.SetExcludeFromStats(ctx, "missing", true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	seedUserWithEmail(t, store, "u1", "u1@example.org", TierFree)
	email, err := admin.SetExcludeFromStats(ctx, "u1", true)
	if err != nil || email == nil || *email != "u1@example.org" {
		t.Fatalf("email = %v, err = %v", email, err)
	}
}

func TestSave_DoesNotClobberExcludeFlag(t *testing.T) {
	_, store, admin := exclusionFixture(t)
	ctx := context.Background()
	seedUserWithEmail(t, store, "u1", "u1@example.org", TierFree)
	if _, err := admin.SetExcludeFromStats(ctx, "u1", true); err != nil {
		t.Fatal(err)
	}
	p, err := store.Get(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	p.SetAutoRenew(true)
	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := admin.Save(ctx, p); err != nil {
		t.Fatalf("admin Save: %v", err)
	}
	got, _ := admin.ExcludedUserIDs(ctx)
	if want := []string{"u1"}; !reflect.DeepEqual(got, want) {
		t.Errorf("flag lost after Save: excluded = %v", got)
	}
}

func TestUserStats_ExcludesFlaggedAndDomainAccounts(t *testing.T) {
	pool, store, admin := exclusionFixture(t)
	ctx := context.Background()
	now := time.Date(2026, 6, 30, 12, 0, 0, 0, time.UTC)

	seedUserWithEmail(t, store, "real", "real@example.org", TierPro)
	seedUserWithEmail(t, store, "dom", "tester@test.example.com", TierPro)
	seedUserWithEmail(t, store, "flag", "flag@example.org", TierPersonal)
	seedUserWithEmail(t, store, "both", "both@test.example.com", TierFree)
	for _, id := range []string{"real", "dom", "flag"} {
		seedZone(t, pool, id, "z1")
	}
	seedZone(t, pool, "flag", "z2")
	seedZone(t, pool, "ghost", "z1")
	if _, err := pool.Exec(ctx, "UPDATE users SET created_at = $1 WHERE user_id = 'real'", now.Add(-2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE users SET created_at = $1 WHERE user_id <> 'real'", now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := admin.AddExcludedDomain(ctx, "test.example.com"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"flag", "both"} {
		if _, err := admin.SetExcludeFromStats(ctx, id, true); err != nil {
			t.Fatal(err)
		}
	}

	got, err := admin.UserStats(ctx, now)
	if err != nil {
		t.Fatalf("UserStats: %v", err)
	}
	if got.Total != 1 || got.ByTier["Pro"] != 1 || got.ByTier["Personal"] != 0 || got.ByTier["Free"] != 0 {
		t.Errorf("total/tier = %d %v, want only the real Pro user", got.Total, got.ByTier)
	}
	if got.Signups24h != 1 || got.MostRecent == nil || got.MostRecent.UserID != "real" {
		t.Errorf("signups/mostRecent = %d %+v", got.Signups24h, got.MostRecent)
	}
	if got.TotalWatchZones != 1 || got.ZeroWatchZones != 0 {
		t.Errorf("watch zones = %d zero = %d, want 1 and 0", got.TotalWatchZones, got.ZeroWatchZones)
	}
	if got.ExcludedByDomain != 2 || got.ExcludedByFlag != 1 {
		t.Errorf("excluded domain/flag = %d/%d, want 2/1", got.ExcludedByDomain, got.ExcludedByFlag)
	}

	paid, err := admin.PaidCandidates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(paid) != 1 || paid[0].UserID != "real" {
		t.Errorf("paid candidates = %v", paid)
	}
}

func TestUserStats_WatchZonesComeFromTableNotCachedCounter(t *testing.T) {
	pool, store, admin := exclusionFixture(t)
	ctx := context.Background()
	seedUserWithEmail(t, store, "has", "has@example.org", TierFree)
	seedUserWithEmail(t, store, "none", "none@example.org", TierFree)
	seedZone(t, pool, "has", "z1")
	seedZone(t, pool, "has", "z2")
	if _, err := pool.Exec(ctx, "UPDATE users SET watch_zone_count = 9 WHERE user_id = 'none'"); err != nil {
		t.Fatal(err)
	}
	got, err := admin.UserStats(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got.TotalWatchZones != 2 || got.ZeroWatchZones != 1 {
		t.Errorf("total = %d zero = %d, want 2 and 1", got.TotalWatchZones, got.ZeroWatchZones)
	}
}

func TestExcludedDomains_AddListRemove(t *testing.T) {
	_, _, admin := exclusionFixture(t)
	ctx := context.Background()
	for _, d := range []string{"b.example.com", "a.example.com", "b.example.com"} {
		if err := admin.AddExcludedDomain(ctx, d); err != nil {
			t.Fatalf("add %s: %v", d, err)
		}
	}
	list, err := admin.ListExcludedDomains(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].Domain != "a.example.com" || list[1].Domain != "b.example.com" {
		t.Fatalf("list = %+v", list)
	}
	if err := admin.RemoveExcludedDomain(ctx, "a.example.com"); err != nil {
		t.Fatal(err)
	}
	if err := admin.RemoveExcludedDomain(ctx, "a.example.com"); !errors.Is(err, ErrNotFound) {
		t.Errorf("second remove err = %v, want ErrNotFound", err)
	}
}

func TestStripeGrants_ReturnsActiveAndGraceStripeOnly(t *testing.T) {
	pool, _, admin := exclusionFixture(t)
	ctx := context.Background()
	now := time.Now()
	ins := func(user, source, ext, status string, interval string) {
		t.Helper()
		_, err := pool.Exec(ctx, `INSERT INTO subscription_grants
			(user_id, source, external_id, tier, billing_interval, status, period_end, last_event_at, created_at, updated_at)
			VALUES ($1, $2, $3, 'Pro', $4, $5, $6, $7, $7, $7)`,
			user, source, ext, interval, status, now.Add(24*time.Hour), now)
		if err != nil {
			t.Fatalf("insert grant: %v", err)
		}
	}
	ins("u1", "stripe", "s1", "active", "month")
	ins("u1", "apple", "a1", "active", "month")
	ins("u2", "stripe", "s2", "expired", "month")
	got, err := admin.StripeGrants(ctx, []string{"u1", "u2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(got["u1"]) != 1 || got["u1"][0].ExternalID != "s1" {
		t.Errorf("grants = %+v", got)
	}
}
