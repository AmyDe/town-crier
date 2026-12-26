//go:build integration

package profiles

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

// newUserPGStore returns a PostgresStore and PostgresAdminStore backed by a
// freshly truncated test database. Integration tests must NOT call t.Parallel:
// pgtest.New holds a session-level advisory lock for mutual exclusion.
func newUserPGStore(t *testing.T) (*PostgresStore, *PostgresAdminStore) {
	t.Helper()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users")
	return NewPostgresStore(pool), NewPostgresAdminStore(pool)
}

// pgProfile builds a deterministic UserProfile for test seeding. It creates a
// profile with a fixed active-at time so dormant/lapsed assertions are stable.
func pgProfile(t *testing.T, userID, email string) *UserProfile {
	t.Helper()
	now := time.Date(2026, 6, 26, 12, 0, 0, 0, time.UTC)
	p, err := NewProfile(userID, email, now)
	if err != nil {
		t.Fatalf("NewProfile(%s): %v", userID, err)
	}
	return p
}

// assertProfileEqual compares two profiles field-by-field, zeroing timestamps
// to microsecond precision (Postgres timestamptz truncates sub-µs).
func assertProfileEqual(t *testing.T, got, want *UserProfile) {
	t.Helper()
	// Round trip: Postgres timestamptz is µs precision; Go time.Time may carry ns.
	g, w := *got, *want
	g.LastActiveAt = got.LastActiveAt.UTC().Truncate(time.Microsecond)
	w.LastActiveAt = want.LastActiveAt.UTC().Truncate(time.Microsecond)
	// CreatedAt is DB-owned (DEFAULT CURRENT_TIMESTAMP): the round-tripped value
	// is the DB insert time, never the in-memory NewProfile timestamp, so it is
	// excluded from the field-by-field comparison. Round-trip presence is
	// asserted separately in SaveGetRoundTrip.
	g.CreatedAt = time.Time{}
	w.CreatedAt = time.Time{}
	g.AppAccountToken, w.AppAccountToken = nil, nil
	if !reflect.DeepEqual(g, w) {
		t.Errorf("profile mismatch:\n got = %+v\nwant = %+v", g, w)
	}
}

// TestPostgresStore_SaveGetRoundTrip writes a profile and reads it back,
// asserting all fields survive the Postgres round-trip unchanged.
func TestPostgresStore_SaveGetRoundTrip(t *testing.T) {
	store, _ := newUserPGStore(t)
	ctx := context.Background()

	p := pgProfile(t, "auth0|rt1", "alice@example.com")
	one := 1
	p.WatchZoneCount = &one
	p.ZonePreferences = map[string]ZonePreferences{
		"zone-abc": {NewApplicationPush: true, NewApplicationEmail: false, DecisionPush: true, DecisionEmail: false},
	}

	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := store.Get(ctx, p.UserID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	assertProfileEqual(t, got, p)
	// created_at is stamped by the DB DEFAULT on insert (Go never writes it), so
	// the round-tripped value must be populated.
	if got.CreatedAt.IsZero() {
		t.Error("CreatedAt: got zero, want DB-stamped creation time")
	}
}

// TestPostgresStore_Get_Miss confirms a missing profile returns ErrNotFound.
func TestPostgresStore_Get_Miss(t *testing.T) {
	store, _ := newUserPGStore(t)

	_, err := store.Get(context.Background(), "auth0|nobody")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get miss: got %v, want ErrNotFound", err)
	}
}

// TestPostgresStore_Delete_Miss confirms that deleting a non-existent profile
// returns ErrNotFound.
func TestPostgresStore_Delete_Miss(t *testing.T) {
	store, _ := newUserPGStore(t)

	err := store.Delete(context.Background(), "auth0|nobody")
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete miss: got %v, want ErrNotFound", err)
	}
}

// TestPostgresStore_Delete_Removes verifies that a saved profile is gone after
// Delete and that Get then returns ErrNotFound.
func TestPostgresStore_Delete_Removes(t *testing.T) {
	store, _ := newUserPGStore(t)
	ctx := context.Background()

	p := pgProfile(t, "auth0|del1", "bob@example.com")
	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := store.Delete(ctx, p.UserID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := store.Get(ctx, p.UserID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("post-Delete Get: got %v, want ErrNotFound", err)
	}
}

// TestPostgresStore_GetWithETag_Miss confirms that GetWithETag for a missing
// profile returns (nil, "", nil) — the watch-zone quota handler treats absence
// as a benign no-op.
func TestPostgresStore_GetWithETag_Miss(t *testing.T) {
	store, _ := newUserPGStore(t)

	got, etag, err := store.GetWithETag(context.Background(), "auth0|nobody")
	if err != nil {
		t.Fatalf("GetWithETag miss: got error %v, want nil", err)
	}
	if got != nil {
		t.Errorf("GetWithETag miss: profile = %v, want nil", got)
	}
	if etag != "" {
		t.Errorf("GetWithETag miss: etag = %q, want empty", etag)
	}
}

// TestPostgresStore_GetWithETag_Present verifies that GetWithETag returns the
// profile and a non-empty, parseable etag for an existing profile. A new row
// always starts at version 0 so the etag should be "0".
func TestPostgresStore_GetWithETag_Present(t *testing.T) {
	store, _ := newUserPGStore(t)
	ctx := context.Background()

	p := pgProfile(t, "auth0|etag1", "carol@example.com")
	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, etag, err := store.GetWithETag(ctx, p.UserID)
	if err != nil {
		t.Fatalf("GetWithETag: %v", err)
	}
	if got == nil {
		t.Fatal("GetWithETag: profile is nil")
	}
	if etag == "" {
		t.Fatal("GetWithETag: etag is empty")
	}
	// New row starts at version 0.
	if etag != "0" {
		t.Errorf("GetWithETag: etag = %q, want \"0\"", etag)
	}
}

// TestPostgresStore_UpdateZoneCountWithCAS_Success verifies the happy path:
// a matching version succeeds and the version increments (etag changes).
func TestPostgresStore_UpdateZoneCountWithCAS_Success(t *testing.T) {
	store, _ := newUserPGStore(t)
	ctx := context.Background()

	p := pgProfile(t, "auth0|cas1", "dave@example.com")
	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save: %v", err)
	}

	_, etag, err := store.GetWithETag(ctx, p.UserID)
	if err != nil {
		t.Fatalf("GetWithETag: %v", err)
	}

	one := 1
	p.WatchZoneCount = &one
	if err := store.UpdateZoneCountWithCAS(ctx, p.UserID, p, etag); err != nil {
		t.Fatalf("UpdateZoneCountWithCAS: %v", err)
	}

	_, newEtag, err := store.GetWithETag(ctx, p.UserID)
	if err != nil {
		t.Fatalf("GetWithETag after CAS: %v", err)
	}
	if newEtag == etag {
		t.Errorf("etag unchanged after CAS success: still %q", etag)
	}
}

// TestPostgresStore_CASRaceProof is the required concurrency proof: two
// goroutines each attempt UpdateZoneCountWithCAS with the same etag; exactly
// one succeeds and the other gets ErrCASPreconditionFailed. This test directly
// exercises the optimistic-lock mechanism that the watch-zone quota handler
// relies on to prevent double-counting.
func TestPostgresStore_CASRaceProof(t *testing.T) {
	store, _ := newUserPGStore(t)
	ctx := context.Background()

	p := pgProfile(t, "auth0|race1", "eve@example.com")
	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save: %v", err)
	}
	_, etag, err := store.GetWithETag(ctx, p.UserID)
	if err != nil {
		t.Fatalf("GetWithETag: %v", err)
	}

	// Both goroutines fire UpdateZoneCountWithCAS concurrently with the same etag.
	// Exactly one must succeed; the other must return ErrCASPreconditionFailed.
	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		successes int
		casErrs   int
		otherErrs []error
	)

	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			one := 1
			cp := *p
			cp.WatchZoneCount = &one
			err := store.UpdateZoneCountWithCAS(ctx, p.UserID, &cp, etag)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case err == nil:
				successes++
			case errors.Is(err, platform.ErrCASPreconditionFailed):
				casErrs++
			default:
				otherErrs = append(otherErrs, err)
			}
		}()
	}
	wg.Wait()

	if len(otherErrs) > 0 {
		t.Fatalf("unexpected errors from CAS race: %v", otherErrs)
	}
	if successes != 1 {
		t.Errorf("CAS race: %d successes, want exactly 1", successes)
	}
	if casErrs != 1 {
		t.Errorf("CAS race: %d precondition failures, want exactly 1", casErrs)
	}
}

// TestPostgresStore_LegacyCoalesceRoundTrip verifies the opt-in default: when
// email_digest_enabled / saved_decision_* are inserted as NULL (legacy profile
// written before these fields existed), they read back as true.
func TestPostgresStore_LegacyCoalesceRoundTrip(t *testing.T) {
	store, _ := newUserPGStore(t)
	ctx := context.Background()

	// Directly INSERT a row with NULL nullable-bool columns, bypassing Save
	// (which always writes non-null booleans).
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	_, err := store.db.Exec(ctx, `
		INSERT INTO users (
			user_id, push_enabled, digest_day,
			email_digest_enabled, saved_decision_push, saved_decision_email,
			zone_preferences, tier, last_active_at, last_active_at_epoch
		) VALUES (
			$1, true, 1,
			NULL, NULL, NULL,
			'{}', 'Free', $2, $3
		)`,
		"auth0|legacy1", now, now.UnixMilli(),
	)
	if err != nil {
		t.Fatalf("INSERT legacy row: %v", err)
	}

	got, err := store.Get(ctx, "auth0|legacy1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !got.Preferences.EmailDigestEnabled {
		t.Error("EmailDigestEnabled: got false, want true (NULL should coalesce to true)")
	}
	if !got.Preferences.SavedDecisionPush {
		t.Error("SavedDecisionPush: got false, want true (NULL should coalesce to true)")
	}
	if !got.Preferences.SavedDecisionEmail {
		t.Error("SavedDecisionEmail: got false, want true (NULL should coalesce to true)")
	}
}

// TestPostgresAdminStore_GetByEmail verifies point-read by email address and
// ErrNotFound for a non-existent email.
func TestPostgresAdminStore_GetByEmail(t *testing.T) {
	store, admin := newUserPGStore(t)
	ctx := context.Background()

	p := pgProfile(t, "auth0|adm1", "frank@example.com")
	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := admin.GetByEmail(ctx, "frank@example.com")
	if err != nil {
		t.Fatalf("GetByEmail: %v", err)
	}
	if got.UserID != p.UserID {
		t.Errorf("GetByEmail: got userID %q, want %q", got.UserID, p.UserID)
	}

	_, err = admin.GetByEmail(ctx, "nobody@example.com")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("GetByEmail miss: got %v, want ErrNotFound", err)
	}
}

// When two rows share an email (an account deleted and recreated), GetByEmail
// must deterministically return the most recently created row.
func TestPostgresAdminStore_GetByEmail_DuplicateEmailPicksNewest(t *testing.T) {
	store, admin := newUserPGStore(t)
	ctx := context.Background()

	older := pgProfile(t, "auth0|dup-old", "dup@example.com")
	if err := store.Save(ctx, older); err != nil {
		t.Fatalf("Save older: %v", err)
	}
	// created_at is DB-stamped (DEFAULT CURRENT_TIMESTAMP, not written by Go) —
	// sleep so the second insert's timestamp is unambiguously later than the
	// first's.
	time.Sleep(10 * time.Millisecond)
	newer := pgProfile(t, "auth0|dup-new", "dup@example.com")
	if err := store.Save(ctx, newer); err != nil {
		t.Fatalf("Save newer: %v", err)
	}

	got, err := admin.GetByEmail(ctx, "dup@example.com")
	if err != nil {
		t.Fatalf("GetByEmail: %v", err)
	}
	if got.UserID != newer.UserID {
		t.Errorf("GetByEmail with duplicate emails: got userID %q, want %q (the newest row)", got.UserID, newer.UserID)
	}
}

// Duplicate rows can share created_at (the 0016 migration backfilled one
// timestamp), so user_id breaks the tie and the result must stay pinned.
func TestPostgresAdminStore_GetByEmail_TiedCreatedAtPicksDeterministically(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users")
	store := NewPostgresStore(pool)
	admin := NewPostgresAdminStore(pool)
	ctx := context.Background()

	a := pgProfile(t, "auth0|dup-tied-a", "tied@example.com")
	if err := store.Save(ctx, a); err != nil {
		t.Fatalf("Save a: %v", err)
	}
	b := pgProfile(t, "auth0|dup-tied-b", "tied@example.com")
	if err := store.Save(ctx, b); err != nil {
		t.Fatalf("Save b: %v", err)
	}
	// Force an exact tie: pin both rows to the same created_at, reproducing the
	// 0016 backfill scenario where the column has no natural distinguishing value.
	tied := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := pool.Exec(ctx, "UPDATE users SET created_at = $1 WHERE user_id IN ($2, $3)", tied, a.UserID, b.UserID); err != nil {
		t.Fatalf("force tied created_at: %v", err)
	}

	want := a.UserID
	if b.UserID > a.UserID {
		want = b.UserID
	}

	for i := 0; i < 5; i++ {
		got, err := admin.GetByEmail(ctx, "tied@example.com")
		if err != nil {
			t.Fatalf("GetByEmail call %d: %v", i, err)
		}
		if got.UserID != want {
			t.Errorf("GetByEmail call %d with tied created_at: got userID %q, want %q (user_id DESC tiebreak)", i, got.UserID, want)
		}
	}
}

// TestPostgresAdminStore_GetByOriginalTransactionID verifies lookup by Apple
// transaction id and ErrNotFound for a missing id.
func TestPostgresAdminStore_GetByOriginalTransactionID(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users")
	store := NewPostgresStore(pool)
	admin := NewPostgresAdminStore(pool)
	ctx := context.Background()

	p := pgProfile(t, "auth0|adm2", "grace@example.com")
	txID := "orig-tx-999"
	p.OriginalTransactionID = &txID
	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save: %v", err)
	}

	got, err := admin.GetByOriginalTransactionID(ctx, txID)
	if err != nil {
		t.Fatalf("GetByOriginalTransactionID: %v", err)
	}
	if got.UserID != p.UserID {
		t.Errorf("GetByOriginalTransactionID: got userID %q, want %q", got.UserID, p.UserID)
	}

	_, err = admin.GetByOriginalTransactionID(ctx, "no-such-tx")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("GetByOriginalTransactionID miss: got %v, want ErrNotFound", err)
	}
}

func lifetimeProfileFixture(t *testing.T) (*UserProfile, time.Time) {
	t.Helper()
	p := pgProfile(t, "auth0|life1", "lifetime@example.com")
	purchased := time.Date(2026, 9, 1, 10, 30, 0, 0, time.UTC)
	p.GrantLifetime(TierPro, "life-orig-1", purchased)
	p.LinkOriginalTransactionID("sub-orig-1")
	p.ActivateAppStoreSubscription(TierPro, time.Date(2027, 9, 1, 10, 30, 0, 0, time.UTC), "uk.towncrierapp.pro.annual", true)
	return p, purchased
}

func requireLifetimeColumns(t *testing.T, got *UserProfile, purchased time.Time) {
	t.Helper()
	if got.LifetimeTier != TierPro {
		t.Errorf("LifetimeTier = %v, want Pro", got.LifetimeTier)
	}
	if got.LifetimeOriginalTransactionID == nil || *got.LifetimeOriginalTransactionID != "life-orig-1" {
		t.Errorf("LifetimeOriginalTransactionID = %v, want life-orig-1", got.LifetimeOriginalTransactionID)
	}
	if got.LifetimePurchasedAt == nil || !got.LifetimePurchasedAt.Equal(purchased) {
		t.Errorf("LifetimePurchasedAt = %v, want %v", got.LifetimePurchasedAt, purchased)
	}
	if got.SubscriptionProductID == nil || *got.SubscriptionProductID != "uk.towncrierapp.pro.annual" {
		t.Errorf("SubscriptionProductID = %v, want uk.towncrierapp.pro.annual", got.SubscriptionProductID)
	}
	if !got.SubscriptionInTrial {
		t.Error("SubscriptionInTrial = false, want true")
	}
}

func TestPostgresStore_LifetimeColumnsRoundTrip(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users")
	store := NewPostgresStore(pool)
	admin := NewPostgresAdminStore(pool)
	ctx := context.Background()

	p, purchased := lifetimeProfileFixture(t)
	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := store.Get(ctx, p.UserID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	requireLifetimeColumns(t, got, purchased)

	got.RevokeLifetime()
	if err := admin.Save(ctx, got); err != nil {
		t.Fatalf("admin Save: %v", err)
	}
	revoked, err := store.Get(ctx, p.UserID)
	if err != nil {
		t.Fatalf("Get after revoke: %v", err)
	}
	if revoked.LifetimeTier != TierFree || revoked.LifetimeOriginalTransactionID != nil || revoked.LifetimePurchasedAt != nil {
		t.Errorf("revoked lifetime = %v/%v/%v, want Free/nil/nil", revoked.LifetimeTier, revoked.LifetimeOriginalTransactionID, revoked.LifetimePurchasedAt)
	}

	revoked.GrantLifetime(TierPro, "life-orig-1", purchased)
	_, etag, err := store.GetWithETag(ctx, p.UserID)
	if err != nil {
		t.Fatalf("GetWithETag: %v", err)
	}
	if err := store.UpdateZoneCountWithCAS(ctx, p.UserID, revoked, etag); err != nil {
		t.Fatalf("UpdateZoneCountWithCAS: %v", err)
	}
	afterCAS, err := store.Get(ctx, p.UserID)
	if err != nil {
		t.Fatalf("Get after CAS: %v", err)
	}
	requireLifetimeColumns(t, afterCAS, purchased)
}

func TestPostgresStore_NewProfileDefaultsToNoLifetime(t *testing.T) {
	store, _ := newUserPGStore(t)
	ctx := context.Background()

	p := pgProfile(t, "auth0|nolife", "nolife@example.com")
	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := store.Get(ctx, p.UserID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.LifetimeTier != TierFree || got.LifetimeOriginalTransactionID != nil || got.LifetimePurchasedAt != nil || got.SubscriptionProductID != nil {
		t.Errorf("defaults = %v/%v/%v/%v, want Free/nil/nil/nil", got.LifetimeTier, got.LifetimeOriginalTransactionID, got.LifetimePurchasedAt, got.SubscriptionProductID)
	}
}

func TestPostgresAdminStore_GetByOriginalTransactionID_FindsByLifetimeID(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users")
	store := NewPostgresStore(pool)
	admin := NewPostgresAdminStore(pool)
	ctx := context.Background()

	p, _ := lifetimeProfileFixture(t)
	other := pgProfile(t, "auth0|other", "other@example.com")
	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save lifetime profile: %v", err)
	}
	if err := store.Save(ctx, other); err != nil {
		t.Fatalf("Save other profile: %v", err)
	}

	for _, id := range []string{"life-orig-1", "sub-orig-1"} {
		got, err := admin.GetByOriginalTransactionID(ctx, id)
		if err != nil {
			t.Fatalf("GetByOriginalTransactionID(%q): %v", id, err)
		}
		if got.UserID != p.UserID {
			t.Errorf("GetByOriginalTransactionID(%q) = %q, want %q", id, got.UserID, p.UserID)
		}
	}
	if _, err := admin.GetByOriginalTransactionID(ctx, "no-such-tx"); !errors.Is(err, ErrNotFound) {
		t.Errorf("miss: got %v, want ErrNotFound", err)
	}
}

func TestPostgresAdminStore_LapsedPaid_ExcludesLifetimeHolder(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users")
	store := NewPostgresStore(pool)
	admin := NewPostgresAdminStore(pool)
	ctx := context.Background()

	now := time.Date(2026, 9, 19, 12, 0, 0, 0, time.UTC)
	holder := pgProfile(t, "auth0|holder", "holder@example.com")
	holder.GrantLifetime(TierPro, "life-orig-2", now.Add(-90*24*time.Hour))
	holder.ActivateSubscription(TierPersonal, now.Add(-30*24*time.Hour))
	if err := store.Save(ctx, holder); err != nil {
		t.Fatalf("Save holder: %v", err)
	}

	lapsed, err := admin.LapsedPaid(ctx, now)
	if err != nil {
		t.Fatalf("LapsedPaid: %v", err)
	}
	if len(lapsed) != 0 {
		t.Errorf("LapsedPaid = %d profiles, want 0 for a lifetime holder", len(lapsed))
	}
}

// TestPostgresAdminStore_ByDigestDay verifies that only profiles whose
// DigestDay matches are returned.
func TestPostgresAdminStore_ByDigestDay(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users")
	store := NewPostgresStore(pool)
	admin := NewPostgresAdminStore(pool)
	ctx := context.Background()

	// Three profiles: two on Monday, one on Tuesday.
	for _, id := range []string{"auth0|adm3a", "auth0|adm3b"} {
		p := pgProfile(t, id, id+"@example.com")
		p.Preferences.DigestDay = time.Monday
		if err := store.Save(ctx, p); err != nil {
			t.Fatalf("Save %s: %v", id, err)
		}
	}
	pTue := pgProfile(t, "auth0|adm3c", "adm3c@example.com")
	pTue.Preferences.DigestDay = time.Tuesday
	if err := store.Save(ctx, pTue); err != nil {
		t.Fatalf("Save Tuesday: %v", err)
	}

	monProfiles, err := admin.ByDigestDay(ctx, time.Monday, time.Time{})
	if err != nil {
		t.Fatalf("ByDigestDay Monday: %v", err)
	}
	if len(monProfiles) != 2 {
		t.Errorf("ByDigestDay Monday: got %d, want 2", len(monProfiles))
	}

	tueProfiles, err := admin.ByDigestDay(ctx, time.Tuesday, time.Time{})
	if err != nil {
		t.Fatalf("ByDigestDay Tuesday: %v", err)
	}
	if len(tueProfiles) != 1 {
		t.Errorf("ByDigestDay Tuesday: got %d, want 1", len(tueProfiles))
	}
}

// TestPostgresAdminStore_Dormant verifies that profiles last active before the
// cutoff are returned and profiles active at or after are excluded.
func TestPostgresAdminStore_Dormant(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users")
	store := NewPostgresStore(pool)
	admin := NewPostgresAdminStore(pool)
	ctx := context.Background()

	cutoff := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	// Dormant: last active before cutoff.
	pDormant := pgProfile(t, "auth0|adm4a", "dorm@example.com")
	pDormant.LastActiveAt = cutoff.Add(-24 * time.Hour)
	if err := store.Save(ctx, pDormant); err != nil {
		t.Fatalf("Save dormant: %v", err)
	}

	// Active: last active after cutoff.
	pActive := pgProfile(t, "auth0|adm4b", "active@example.com")
	pActive.LastActiveAt = cutoff.Add(24 * time.Hour)
	if err := store.Save(ctx, pActive); err != nil {
		t.Fatalf("Save active: %v", err)
	}

	dormant, err := admin.Dormant(ctx, cutoff, cutoff)
	if err != nil {
		t.Fatalf("Dormant: %v", err)
	}
	if len(dormant) != 1 {
		t.Errorf("Dormant: got %d profiles, want 1", len(dormant))
	}
	if len(dormant) > 0 && dormant[0].UserID != pDormant.UserID {
		t.Errorf("Dormant: got userID %q, want %q", dormant[0].UserID, pDormant.UserID)
	}
}

func TestPostgresAdminStore_DormantKeepsRecentlyEndedPlans(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users", "subscription_grants")
	store := NewPostgresStore(pool)
	admin := NewPostgresAdminStore(pool)
	ctx := context.Background()

	now := time.Date(2026, 6, 14, 0, 0, 0, 0, time.UTC)
	cutoff, planEndedAfter := now.AddDate(-1, 0, 0), now.AddDate(0, 0, -30)
	ago := func(days int) *time.Time { at := now.AddDate(0, 0, -days); return &at }
	type grant struct {
		status             string
		periodEnd, graceTo *time.Time
		lastEvent          *time.Time
	}
	epoch := time.Unix(0, 0).UTC()

	cases := []struct {
		name   string
		grants []grant
		erase  bool
	}{
		{"no grants", nil, true},
		{"active ended 29 days ago", []grant{{"active", ago(29), nil, ago(400)}}, false},
		{"active ended 31 days ago", []grant{{"active", ago(31), nil, ago(400)}}, true},
		{"active ended exactly 30 days ago", []grant{{"active", ago(30), nil, ago(400)}}, true},
		{"grace runs past period end", []grant{{"grace", ago(36), ago(29), ago(36)}}, false},
		{"grace ended 31 days ago", []grant{{"grace", ago(38), ago(31), ago(38)}}, true},
		{"expired 29 days ago", []grant{{"expired", ago(60), nil, ago(29)}}, false},
		{"expired 31 days ago", []grant{{"expired", ago(31), nil, ago(31)}}, true},
		{"expired with an older event than its period end", []grant{{"expired", ago(29), nil, ago(59)}}, false},
		{"expired by the backfill", []grant{{"expired", ago(29), nil, &epoch}}, false},
		{"revoked recently", []grant{{"revoked", ago(-300), nil, ago(1)}}, false},
		{"revoked 31 days ago", []grant{{"revoked", ago(-300), nil, ago(31)}}, true},
		{"one old and one recent", []grant{{"expired", ago(200), nil, ago(200)}, {"expired", ago(10), nil, ago(10)}}, false},
	}

	want := map[string]bool{}
	for i, tc := range cases {
		userID := fmt.Sprintf("auth0|margin%d", i)
		p := pgProfile(t, userID, "")
		p.LastActiveAt = cutoff.Add(-24 * time.Hour)
		if err := store.Save(ctx, p); err != nil {
			t.Fatalf("Save: %v", err)
		}
		for j, g := range tc.grants {
			_, err := pool.Exec(ctx, `INSERT INTO subscription_grants
				(user_id, source, external_id, tier, billing_interval, status, period_end, grace_until, last_event_at, created_at, updated_at)
				VALUES ($1, 'apple', $2, 'Pro', 'month', $3, $4, $5, $6, $6, $6)`,
				userID, fmt.Sprintf("%s-%d", userID, j), g.status, g.periodEnd, g.graceTo, g.lastEvent)
			if err != nil {
				t.Fatalf("insert grant: %v", err)
			}
		}
		if tc.erase {
			want[tc.name] = true
		}
	}

	dormant, err := admin.Dormant(ctx, cutoff, planEndedAfter)
	if err != nil {
		t.Fatalf("Dormant: %v", err)
	}
	got := map[string]bool{}
	for _, p := range dormant {
		var i int
		if _, err := fmt.Sscanf(p.UserID, "auth0|margin%d", &i); err != nil {
			t.Fatalf("user id %q: %v", p.UserID, err)
		}
		got[cases[i].name] = true
	}
	if !maps.Equal(got, want) {
		t.Errorf("returned for erasure = %v, want %v", got, want)
	}
}

// TestPostgresAdminStore_LapsedPaid verifies that profiles with a paid tier but
// a past subscription expiry appear in LapsedPaid, while active paid and free
// tier profiles do not.
func TestPostgresAdminStore_LapsedPaid(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users")
	store := NewPostgresStore(pool)
	admin := NewPostgresAdminStore(pool)
	ctx := context.Background()

	now := time.Date(2026, 6, 26, 12, 0, 0, 0, time.UTC)

	// Lapsed: Personal tier, expired 30 days ago.
	pLapsed := pgProfile(t, "auth0|adm5a", "lapsed@example.com")
	pLapsed.Tier = TierPersonal
	exp := now.Add(-30 * 24 * time.Hour)
	pLapsed.SubscriptionExpiry = &exp
	if err := store.Save(ctx, pLapsed); err != nil {
		t.Fatalf("Save lapsed: %v", err)
	}

	// Active paid: Personal tier, expiry in the future.
	pPaid := pgProfile(t, "auth0|adm5b", "paid@example.com")
	pPaid.Tier = TierPersonal
	future := now.Add(30 * 24 * time.Hour)
	pPaid.SubscriptionExpiry = &future
	if err := store.Save(ctx, pPaid); err != nil {
		t.Fatalf("Save paid: %v", err)
	}

	// Free tier: should never appear.
	pFree := pgProfile(t, "auth0|adm5c", "free@example.com")
	if err := store.Save(ctx, pFree); err != nil {
		t.Fatalf("Save free: %v", err)
	}

	lapsed, err := admin.LapsedPaid(ctx, now)
	if err != nil {
		t.Fatalf("LapsedPaid: %v", err)
	}
	if len(lapsed) != 1 {
		t.Errorf("LapsedPaid: got %d profiles, want 1", len(lapsed))
	}
	if len(lapsed) > 0 && lapsed[0].UserID != pLapsed.UserID {
		t.Errorf("LapsedPaid: got userID %q, want %q", lapsed[0].UserID, pLapsed.UserID)
	}
}

// TestPostgresAdminStore_Save verifies that the admin Save method upserts a
// profile (same contract as PostgresStore.Save but accessible from the admin
// surface — used by the subscription sweep).
func TestPostgresAdminStore_Save(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users")
	store := NewPostgresStore(pool)
	admin := NewPostgresAdminStore(pool)
	ctx := context.Background()

	p := pgProfile(t, "auth0|adm6", "hannah@example.com")
	if err := admin.Save(ctx, p); err != nil {
		t.Fatalf("admin Save: %v", err)
	}
	got, err := store.Get(ctx, p.UserID)
	if err != nil {
		t.Fatalf("Get after admin Save: %v", err)
	}
	if got.UserID != p.UserID {
		t.Errorf("admin Save: got userID %q, want %q", got.UserID, p.UserID)
	}
}

// TestPostgresAdminStore_List_Pagination verifies that List pages correctly
// through profiles ordered by (created_at, user_id) using the compound keyset
// cursor, and that an email filter narrows results. Every seeded row is forced
// to share a created_at so the test exercises the user_id tiebreak — the exact
// state the backfill migration leaves pre-existing rows in.
func TestPostgresAdminStore_List_Pagination(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users")
	store := NewPostgresStore(pool)
	admin := NewPostgresAdminStore(pool)
	ctx := context.Background()

	// Seed 5 profiles with deterministic, ordered IDs so pagination order is stable.
	for i := 1; i <= 5; i++ {
		id := "auth0|list" + string(rune('0'+i))
		email := id + "@example.com"
		if err := store.Save(ctx, pgProfile(t, id, email)); err != nil {
			t.Fatalf("Save %s: %v", id, err)
		}
	}
	// Force an identical created_at on every row so ordering falls through to the
	// user_id tiebreak (the realistic post-backfill state).
	if _, err := pool.Exec(ctx, "UPDATE users SET created_at = '2020-01-01T00:00:00Z'"); err != nil {
		t.Fatalf("force created_at: %v", err)
	}

	// Page 1: first 3.
	page1, err := admin.List(ctx, "", 3, "")
	if err != nil {
		t.Fatalf("List page 1: %v", err)
	}
	if len(page1.Profiles) != 3 {
		t.Errorf("page 1: got %d profiles, want 3", len(page1.Profiles))
	}
	if page1.ContinuationToken == "" {
		t.Error("page 1: expected continuation token, got empty")
	}

	// Page 2: next 2 using token.
	page2, err := admin.List(ctx, "", 3, page1.ContinuationToken)
	if err != nil {
		t.Fatalf("List page 2: %v", err)
	}
	if len(page2.Profiles) != 2 {
		t.Errorf("page 2: got %d profiles, want 2", len(page2.Profiles))
	}
	if page2.ContinuationToken != "" {
		t.Errorf("page 2: expected empty token (last page), got %q", page2.ContinuationToken)
	}

	// The compound cursor must page stably in user_id order across the two pages
	// when created_at ties: list1..list5 with no gaps or repeats.
	var gotIDs []string
	for _, p := range append(page1.Profiles, page2.Profiles...) {
		gotIDs = append(gotIDs, p.UserID)
	}
	wantIDs := []string{"auth0|list1", "auth0|list2", "auth0|list3", "auth0|list4", "auth0|list5"}
	if !reflect.DeepEqual(gotIDs, wantIDs) {
		t.Errorf("paged order = %v, want %v", gotIDs, wantIDs)
	}

	// Email filter: only profile 3 matches "list3".
	filtered, err := admin.List(ctx, "list3", 10, "")
	if err != nil {
		t.Fatalf("List filtered: %v", err)
	}
	if len(filtered.Profiles) != 1 {
		t.Errorf("filtered: got %d profiles, want 1", len(filtered.Profiles))
	}
}

// TestPostgresAdminStore_PaidCandidates loads every stored-paid-tier profile
// unfiltered — including a lapsed one — so the caller classifies in Go via
// EffectiveTier. Free-tier profiles never appear.
func TestPostgresAdminStore_PaidCandidates(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users")
	store := NewPostgresStore(pool)
	admin := NewPostgresAdminStore(pool)
	ctx := context.Background()

	now := time.Date(2026, 6, 26, 12, 0, 0, 0, time.UTC)

	// Lapsed paid: Personal, expired 30 days ago (must STILL be returned).
	pLapsed := pgProfile(t, "auth0|pc-lapsed", "lapsed@example.com")
	pLapsed.Tier = TierPersonal
	exp := now.Add(-30 * 24 * time.Hour)
	pLapsed.SubscriptionExpiry = &exp
	// Active paid: Pro, expiry in the future.
	pActive := pgProfile(t, "auth0|pc-active", "active@example.com")
	pActive.Tier = TierPro
	future := now.Add(30 * 24 * time.Hour)
	pActive.SubscriptionExpiry = &future
	// Free: must never appear.
	pFree := pgProfile(t, "auth0|pc-free", "free@example.com")
	for _, p := range []*UserProfile{pLapsed, pActive, pFree} {
		if err := store.Save(ctx, p); err != nil {
			t.Fatalf("Save %s: %v", p.UserID, err)
		}
	}

	got, err := admin.PaidCandidates(ctx)
	if err != nil {
		t.Fatalf("PaidCandidates: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("candidates: got %d, want 2 (lapsed NOT filtered, free excluded)", len(got))
	}
	ids := map[string]bool{}
	for _, p := range got {
		ids[p.UserID] = true
	}
	if !ids["auth0|pc-lapsed"] || !ids["auth0|pc-active"] {
		t.Errorf("candidates: got %v, want both paid users incl. the lapsed one", ids)
	}
	if ids["auth0|pc-free"] {
		t.Error("Free-tier profile must not be a paid candidate")
	}
}

// TestPostgresAdminStore_UserStats exercises the full aggregate against a real
// DB: total, per-tier breakdown, signup windows, most-recent signup, active
// windows, zero-watch-zone / no-email counts, and total watch zones — none of
// which a hand-written fake can honestly model.
func TestPostgresAdminStore_UserStats(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users", "watch_zones")
	store := NewPostgresStore(pool)
	admin := NewPostgresAdminStore(pool)
	ctx := context.Background()

	now := time.Date(2026, 6, 30, 12, 0, 0, 0, time.UTC)

	// Empty base: everything zero, MostRecent nil.
	empty, err := admin.UserStats(ctx, now)
	if err != nil {
		t.Fatalf("UserStats empty: %v", err)
	}
	if empty.Total != 0 || empty.MostRecent != nil || empty.TotalWatchZones != 0 {
		t.Errorf("UserStats empty: got %+v, want zero totals and nil MostRecent", empty)
	}

	// seedUser saves a profile with a given tier / email / watch-zone count /
	// last-active, then forces created_at (DB-owned) to the requested instant.
	seedUser := func(id, email string, tier SubscriptionTier, wz *int, lastActive, createdAt time.Time) {
		t.Helper()
		p, perr := NewProfile(id, email, now)
		if perr != nil {
			t.Fatalf("NewProfile %s: %v", id, perr)
		}
		p.Tier = tier
		p.WatchZoneCount = wz
		p.LastActiveAt = lastActive
		if serr := store.Save(ctx, p); serr != nil {
			t.Fatalf("Save %s: %v", id, serr)
		}
		if _, uerr := pool.Exec(ctx, "UPDATE users SET created_at = $1 WHERE user_id = $2", createdAt, id); uerr != nil {
			t.Fatalf("force created_at %s: %v", id, uerr)
		}
	}

	wz2, wz0, wz5 := 2, 0, 5
	seedUser("auth0|uA", "a@example.com", TierFree, &wz2, now.Add(-1*time.Hour), now.Add(-2*time.Hour))
	seedUser("auth0|uB", "b@example.com", TierPersonal, &wz0, now.Add(-3*24*time.Hour), now.Add(-3*24*time.Hour))
	seedUser("auth0|uC", "", TierPro, nil, now.Add(-40*24*time.Hour), now.Add(-10*24*time.Hour))
	seedUser("auth0|uD", "d@example.com", TierFree, &wz5, now.Add(-2*time.Hour), now.Add(-40*24*time.Hour))

	for _, z := range []struct {
		user string
		n    int
	}{{"auth0|uA", 2}, {"auth0|uD", 5}} {
		for i := range z.n {
			seedZone(t, pool, z.user, fmt.Sprintf("zone-%d", i))
		}
	}

	got, err := admin.UserStats(ctx, now)
	if err != nil {
		t.Fatalf("UserStats: %v", err)
	}
	if got.Total != 4 {
		t.Errorf("Total: got %d, want 4", got.Total)
	}
	if got.ByTier["Free"] != 2 || got.ByTier["Personal"] != 1 || got.ByTier["Pro"] != 1 {
		t.Errorf("ByTier: got %+v, want Free:2 Personal:1 Pro:1", got.ByTier)
	}
	if got.Signups24h != 1 || got.Signups7d != 2 || got.Signups30d != 3 {
		t.Errorf("signups: got %d/%d/%d, want 1/2/3", got.Signups24h, got.Signups7d, got.Signups30d)
	}
	if got.Active24h != 2 || got.Active7d != 3 {
		t.Errorf("active: got %d/%d, want 2/3", got.Active24h, got.Active7d)
	}
	if got.ZeroWatchZones != 2 {
		t.Errorf("ZeroWatchZones: got %d, want 2 (uB, uC have no zone rows)", got.ZeroWatchZones)
	}
	if got.NoEmail != 1 {
		t.Errorf("NoEmail: got %d, want 1 (uC)", got.NoEmail)
	}
	if got.TotalWatchZones != 7 {
		t.Errorf("TotalWatchZones: got %d, want 7 (2 zone rows for uA, 5 for uD)", got.TotalWatchZones)
	}
	if got.MostRecent == nil || got.MostRecent.UserID != "auth0|uA" {
		t.Fatalf("MostRecent: got %+v, want auth0|uA", got.MostRecent)
	}
	if got.MostRecent.Email == nil || *got.MostRecent.Email != "a@example.com" {
		t.Errorf("MostRecent.Email: got %v, want a@example.com", got.MostRecent.Email)
	}
}

func TestPostgresStore_SubscriptionInTrialRoundTrip(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users")
	store := NewPostgresStore(pool)
	admin := NewPostgresAdminStore(pool)
	ctx := context.Background()
	expiry := time.Date(2027, 9, 1, 10, 30, 0, 0, time.UTC)

	p := pgProfile(t, "auth0|trial1", "trial@example.com")
	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save default: %v", err)
	}
	got, err := store.Get(ctx, p.UserID)
	if err != nil {
		t.Fatalf("Get default: %v", err)
	}
	if got.SubscriptionInTrial {
		t.Error("new profile SubscriptionInTrial = true, want false")
	}

	got.ActivateAppStoreSubscription(TierPersonal, expiry, "uk.towncrierapp.personal.monthly", true)
	if err := admin.Save(ctx, got); err != nil {
		t.Fatalf("admin Save trial: %v", err)
	}
	got, err = store.Get(ctx, p.UserID)
	if err != nil {
		t.Fatalf("Get after admin save: %v", err)
	}
	if !got.SubscriptionInTrial {
		t.Error("after admin Save SubscriptionInTrial = false, want true")
	}

	got.ActivateAppStoreSubscription(TierPersonal, expiry, "uk.towncrierapp.personal.monthly", false)
	_, etag, err := store.GetWithETag(ctx, p.UserID)
	if err != nil {
		t.Fatalf("GetWithETag: %v", err)
	}
	if err := store.UpdateZoneCountWithCAS(ctx, p.UserID, got, etag); err != nil {
		t.Fatalf("UpdateZoneCountWithCAS: %v", err)
	}
	got, err = store.Get(ctx, p.UserID)
	if err != nil {
		t.Fatalf("Get after CAS: %v", err)
	}
	if got.SubscriptionInTrial {
		t.Error("after CAS update SubscriptionInTrial = true, want false")
	}
}

func TestPostgresStore_Save_StaleProfileFailsAfterConcurrentWrite(t *testing.T) {
	store, _ := newUserPGStore(t)
	ctx := context.Background()

	if err := store.Save(ctx, pgProfile(t, "auth0|ver1", "ver1@example.com")); err != nil {
		t.Fatalf("Save: %v", err)
	}
	stale, err := store.Get(ctx, "auth0|ver1")
	if err != nil {
		t.Fatalf("Get stale: %v", err)
	}
	fresh, err := store.Get(ctx, "auth0|ver1")
	if err != nil {
		t.Fatalf("Get fresh: %v", err)
	}
	fresh.ActivateSubscription(TierPro, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	if err := store.Save(ctx, fresh); err != nil {
		t.Fatalf("Save fresh: %v", err)
	}

	stale.UpdatePreferences(NotificationPreferences{PushEnabled: false})
	err = store.Save(ctx, stale)
	if !errors.Is(err, platform.ErrCASPreconditionFailed) {
		t.Fatalf("Save stale: got %v, want ErrCASPreconditionFailed", err)
	}

	got, err := store.Get(ctx, "auth0|ver1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Tier != TierPro {
		t.Errorf("Tier: got %v, want %v", got.Tier, TierPro)
	}
	if got.Version != 1 {
		t.Errorf("Version: got %d, want 1", got.Version)
	}
}

func TestPostgresStore_Save_SecondInsertOfSameUserFails(t *testing.T) {
	store, _ := newUserPGStore(t)
	ctx := context.Background()

	if err := store.Save(ctx, pgProfile(t, "auth0|dup1", "a@example.com")); err != nil {
		t.Fatalf("Save first: %v", err)
	}
	err := store.Save(ctx, pgProfile(t, "auth0|dup1", "b@example.com"))
	if !errors.Is(err, platform.ErrCASPreconditionFailed) {
		t.Fatalf("Save second insert: got %v, want ErrCASPreconditionFailed", err)
	}
	got, err := store.Get(ctx, "auth0|dup1")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Email == nil || *got.Email != "a@example.com" {
		t.Errorf("Email: got %v, want a@example.com", got.Email)
	}
}

func TestPostgresStore_Save_UpdateAndCASShareVersionCounter(t *testing.T) {
	store, _ := newUserPGStore(t)
	ctx := context.Background()

	if err := store.Save(ctx, pgProfile(t, "auth0|ver2", "ver2@example.com")); err != nil {
		t.Fatalf("Save: %v", err)
	}
	p, etag, err := store.GetWithETag(ctx, "auth0|ver2")
	if err != nil || p == nil {
		t.Fatalf("GetWithETag: %v", err)
	}
	one := 1
	p.WatchZoneCount = &one
	if err := store.UpdateZoneCountWithCAS(ctx, p.UserID, p, etag); err != nil {
		t.Fatalf("UpdateZoneCountWithCAS: %v", err)
	}
	loaded, err := store.Get(ctx, "auth0|ver2")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if loaded.Version != 1 {
		t.Fatalf("Version after CAS: got %d, want 1", loaded.Version)
	}
	if err := store.Save(ctx, loaded); err != nil {
		t.Fatalf("Save after CAS: %v", err)
	}
	if loaded.Version != 2 {
		t.Errorf("Version after Save: got %d, want 2", loaded.Version)
	}
	if err := store.UpdateZoneCountWithCAS(ctx, p.UserID, p, etag); !errors.Is(err, platform.ErrCASPreconditionFailed) {
		t.Errorf("CAS with stale etag: got %v, want ErrCASPreconditionFailed", err)
	}
}

func TestPostgresStore_RecordActivity_ChangesOnlyActivityColumns(t *testing.T) {
	store, _ := newUserPGStore(t)
	ctx := context.Background()

	p := pgProfile(t, "auth0|act1", "act1@example.com")
	p.ActivateSubscription(TierPro, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC))
	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save: %v", err)
	}

	at := time.Date(2026, 7, 1, 9, 0, 0, 0, time.UTC)
	if err := store.RecordActivity(ctx, p.UserID, at); err != nil {
		t.Fatalf("RecordActivity: %v", err)
	}

	got, err := store.Get(ctx, p.UserID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if !got.LastActiveAt.Equal(at) {
		t.Errorf("LastActiveAt: got %v, want %v", got.LastActiveAt, at)
	}
	if got.Tier != TierPro {
		t.Errorf("Tier: got %v, want %v", got.Tier, TierPro)
	}
	if got.Version != 0 {
		t.Errorf("Version: got %d, want 0", got.Version)
	}
}

func TestPostgresStore_RecordActivity_UnknownUserIsNoOp(t *testing.T) {
	store, _ := newUserPGStore(t)
	if err := store.RecordActivity(context.Background(), "auth0|nobody", time.Now()); err != nil {
		t.Fatalf("RecordActivity: %v", err)
	}
}

func TestPostgresStore_Save_InsertWithClaimedTransactionID(t *testing.T) {
	store, _ := newUserPGStore(t)
	ctx := context.Background()

	first := pgProfile(t, "auth0|owner", "owner@example.com")
	first.LinkOriginalTransactionID("txn-shared")
	if err := store.Save(ctx, first); err != nil {
		t.Fatalf("Save first: %v", err)
	}

	second := pgProfile(t, "auth0|other", "other@example.com")
	second.LinkOriginalTransactionID("txn-shared")
	err := store.Save(ctx, second)

	if !errors.Is(err, ErrTransactionClaimed) {
		t.Fatalf("Save err = %v, want ErrTransactionClaimed", err)
	}
	if errors.Is(err, platform.ErrCASPreconditionFailed) {
		t.Error("claimed transaction must not look like a version conflict")
	}
}

func TestPostgresStore_Save_UpdateWithClaimedTransactionID(t *testing.T) {
	store, _ := newUserPGStore(t)
	ctx := context.Background()

	first := pgProfile(t, "auth0|owner", "owner@example.com")
	first.LinkOriginalTransactionID("txn-shared")
	if err := store.Save(ctx, first); err != nil {
		t.Fatalf("Save first: %v", err)
	}
	second := pgProfile(t, "auth0|other", "other@example.com")
	if err := store.Save(ctx, second); err != nil {
		t.Fatalf("Save second: %v", err)
	}

	loaded, err := store.Get(ctx, second.UserID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	loaded.LinkOriginalTransactionID("txn-shared")
	err = store.Save(ctx, loaded)

	if !errors.Is(err, ErrTransactionClaimed) {
		t.Fatalf("Save err = %v, want ErrTransactionClaimed", err)
	}
	if errors.Is(err, platform.ErrCASPreconditionFailed) {
		t.Error("claimed transaction must not look like a version conflict")
	}
}

func TestPostgresStore_Save_ManyProfilesWithoutTransactionID(t *testing.T) {
	store, _ := newUserPGStore(t)
	ctx := context.Background()

	for _, id := range []string{"auth0|a", "auth0|b"} {
		if err := store.Save(ctx, pgProfile(t, id, id+"@example.com")); err != nil {
			t.Fatalf("Save %s: %v", id, err)
		}
	}
}

func TestPostgresAdminStore_MarkWeeklyDigestSent_FiltersByDigestDay(t *testing.T) {
	store, admin := newUserPGStore(t)
	ctx := context.Background()

	for _, id := range []string{"auth0|wd-a", "auth0|wd-b", "auth0|wd-c"} {
		p := pgProfile(t, id, id+"@example.com")
		p.Preferences.DigestDay = time.Monday
		if err := store.Save(ctx, p); err != nil {
			t.Fatalf("Save %s: %v", id, err)
		}
	}
	cycleStart := time.Date(2026, 6, 22, 0, 0, 0, 0, time.UTC)

	if err := admin.MarkWeeklyDigestSent(ctx, "auth0|wd-a", cycleStart.Add(time.Hour)); err != nil {
		t.Fatalf("MarkWeeklyDigestSent current: %v", err)
	}
	if err := admin.MarkWeeklyDigestSent(ctx, "auth0|wd-b", cycleStart.Add(-time.Hour)); err != nil {
		t.Fatalf("MarkWeeklyDigestSent earlier: %v", err)
	}

	got, err := admin.ByDigestDay(ctx, time.Monday, cycleStart)
	if err != nil {
		t.Fatalf("ByDigestDay: %v", err)
	}
	ids := map[string]bool{}
	for _, p := range got {
		ids[p.UserID] = true
	}
	if len(got) != 2 || ids["auth0|wd-a"] || !ids["auth0|wd-b"] || !ids["auth0|wd-c"] {
		t.Errorf("ByDigestDay returned %v, want wd-b and wd-c only", ids)
	}
}

func TestPostgresAdminStore_MarkWeeklyDigestSent_LeavesProfileUntouched(t *testing.T) {
	store, admin := newUserPGStore(t)
	ctx := context.Background()

	p := pgProfile(t, "auth0|wd-v", "wdv@example.com")
	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save: %v", err)
	}
	before, err := store.Get(ctx, p.UserID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if err := admin.MarkWeeklyDigestSent(ctx, p.UserID, time.Now()); err != nil {
		t.Fatalf("MarkWeeklyDigestSent: %v", err)
	}
	after, err := store.Get(ctx, p.UserID)
	if err != nil {
		t.Fatalf("Get after: %v", err)
	}
	assertProfileEqual(t, after, before)
	if err := store.Save(ctx, after); err != nil {
		t.Fatalf("Save after mark: %v", err)
	}
}

func TestPostgresAdminStore_MarkWeeklyDigestSent_UnknownUser(t *testing.T) {
	_, admin := newUserPGStore(t)
	err := admin.MarkWeeklyDigestSent(context.Background(), "auth0|nobody", time.Now())
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("got %v, want ErrNotFound", err)
	}
}

func TestPostgresAdminStore_ByDigestDay_OrdersByUserID(t *testing.T) {
	store, admin := newUserPGStore(t)
	ctx := context.Background()

	for _, id := range []string{"auth0|ord-c", "auth0|ord-a", "auth0|ord-d", "auth0|ord-b"} {
		p := pgProfile(t, id, id+"@example.com")
		p.Preferences.DigestDay = time.Monday
		if err := store.Save(ctx, p); err != nil {
			t.Fatalf("Save %s: %v", id, err)
		}
	}

	got, err := admin.ByDigestDay(ctx, time.Monday, time.Time{})
	if err != nil {
		t.Fatalf("ByDigestDay: %v", err)
	}
	want := []string{"auth0|ord-a", "auth0|ord-b", "auth0|ord-c", "auth0|ord-d"}
	if len(got) != len(want) {
		t.Fatalf("ByDigestDay returned %d profiles, want %d", len(got), len(want))
	}
	for i, p := range got {
		if p.UserID != want[i] {
			t.Errorf("position %d = %q, want %q", i, p.UserID, want[i])
		}
	}
}

func TestPostgresStore_SubscriptionAutoRenewRoundTrip(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users")
	store := NewPostgresStore(pool)
	admin := NewPostgresAdminStore(pool)
	ctx := context.Background()

	p := pgProfile(t, "auth0|renew1", "renew@example.com")
	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save default: %v", err)
	}
	got, err := store.Get(ctx, p.UserID)
	if err != nil {
		t.Fatalf("Get default: %v", err)
	}
	if got.SubscriptionAutoRenew != nil {
		t.Errorf("new profile SubscriptionAutoRenew = %v, want nil (unknown)", *got.SubscriptionAutoRenew)
	}

	got.SetAutoRenew(false)
	if err := admin.Save(ctx, got); err != nil {
		t.Fatalf("admin Save: %v", err)
	}
	got, err = store.Get(ctx, p.UserID)
	if err != nil {
		t.Fatalf("Get after admin save: %v", err)
	}
	if got.SubscriptionAutoRenew == nil || *got.SubscriptionAutoRenew {
		t.Errorf("after admin Save SubscriptionAutoRenew = %v, want false", got.SubscriptionAutoRenew)
	}

	got.SetAutoRenew(true)
	_, etag, err := store.GetWithETag(ctx, p.UserID)
	if err != nil {
		t.Fatalf("GetWithETag: %v", err)
	}
	if err := store.UpdateZoneCountWithCAS(ctx, p.UserID, got, etag); err != nil {
		t.Fatalf("UpdateZoneCountWithCAS: %v", err)
	}
	got, err = store.Get(ctx, p.UserID)
	if err != nil {
		t.Fatalf("Get after CAS: %v", err)
	}
	if got.SubscriptionAutoRenew == nil || !*got.SubscriptionAutoRenew {
		t.Errorf("after CAS update SubscriptionAutoRenew = %v, want true", got.SubscriptionAutoRenew)
	}
}

func TestPostgresStore_BillingColumnsAreOwnedByTheDatabase(t *testing.T) {
	store, _ := newUserPGStore(t)
	ctx := context.Background()
	p := pgProfile(t, "auth0|billing", "")
	if err := store.Save(ctx, p); err != nil {
		t.Fatalf("Save: %v", err)
	}
	stored, err := store.Get(ctx, p.UserID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if stored.AppAccountToken == nil || stored.StripeCustomerID != nil {
		t.Fatalf("token = %v, customer = %v, want a token and no customer", stored.AppAccountToken, stored.StripeCustomerID)
	}
	if _, err := store.db.Exec(ctx, `UPDATE users SET stripe_customer_id = 'cus_1' WHERE user_id = $1`, p.UserID); err != nil {
		t.Fatalf("set customer: %v", err)
	}

	other := "0b7a2c4e-1111-4222-8333-944445555666"
	stored.AppAccountToken, stored.StripeCustomerID = &other, nil
	if err := store.Save(ctx, stored); err != nil {
		t.Fatalf("Save: %v", err)
	}
	again, err := store.Get(ctx, p.UserID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if again.AppAccountToken == nil || *again.AppAccountToken == other {
		t.Errorf("Save wrote the app account token: %v", again.AppAccountToken)
	}
	if again.StripeCustomerID == nil || *again.StripeCustomerID != "cus_1" {
		t.Errorf("Save wrote the customer id: %v", again.StripeCustomerID)
	}
}

func TestPostgresAdminStore_GetByAppAccountToken(t *testing.T) {
	store, admin := newUserPGStore(t)
	ctx := context.Background()
	if err := store.Save(ctx, pgProfile(t, "auth0|token", "")); err != nil {
		t.Fatalf("Save: %v", err)
	}
	saved, err := store.Get(ctx, "auth0|token")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}

	got, err := admin.GetByAppAccountToken(ctx, *saved.AppAccountToken)
	if err != nil || got.UserID != saved.UserID {
		t.Fatalf("GetByAppAccountToken = %v, %v", got, err)
	}
	for _, token := range []string{"0b7a2c4e-1111-4222-8333-944445555666", "not-a-uuid", ""} {
		if _, err := admin.GetByAppAccountToken(ctx, token); !errors.Is(err, ErrNotFound) {
			t.Errorf("GetByAppAccountToken(%q) err = %v, want ErrNotFound", token, err)
		}
	}
}
