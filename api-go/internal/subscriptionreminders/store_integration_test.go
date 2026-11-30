//go:build integration

package subscriptionreminders

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

// newPGStore returns the store and the raw pool from a single pgtest.New call
// (a second call would self-deadlock on the harness advisory lock). Integration
// tests must not call t.Parallel.
func newPGStore(t *testing.T) (*PostgresStore, *pgxpool.Pool) {
	t.Helper()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users")
	return NewPostgresStore(pool), pool
}

func seedUser(t *testing.T, pool *pgxpool.Pool, userID string) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
INSERT INTO users (user_id, push_enabled, digest_day, tier, last_active_at, last_active_at_epoch, version)
VALUES ($1, true, 1, 'Free', now(), 0, 0)`, userID)
	if err != nil {
		t.Fatalf("seed user %q: %v", userID, err)
	}
}

func reminderCount(t *testing.T, pool *pgxpool.Pool, userID string) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(),
		"SELECT count(*) FROM subscription_reminders WHERE user_id = $1", userID).Scan(&n); err != nil {
		t.Fatalf("count reminders: %v", err)
	}
	return n
}

var periodEnd = time.Date(2027, 3, 1, 12, 0, 0, 0, time.UTC)

func TestPostgresStore_Claim_OnceThenNoOp(t *testing.T) {
	ctx := context.Background()
	store, pool := newPGStore(t)
	seedUser(t, pool, "u1")
	claim := Claim{UserID: "u1", Kind: KindTrialEnding, PeriodEnd: periodEnd}

	first, err := store.Claim(ctx, claim)
	if err != nil {
		t.Fatalf("first Claim: %v", err)
	}
	if !first {
		t.Error("first Claim = false, want true")
	}
	second, err := store.Claim(ctx, claim)
	if err != nil {
		t.Fatalf("second Claim: %v", err)
	}
	if second {
		t.Error("second Claim = true, want false (already claimed)")
	}
	if n := reminderCount(t, pool, "u1"); n != 1 {
		t.Errorf("rows = %d, want 1", n)
	}
}

func TestPostgresStore_Claim_KeyedOnKindAndPeriodEnd(t *testing.T) {
	ctx := context.Background()
	store, pool := newPGStore(t)
	seedUser(t, pool, "u1")
	base := Claim{UserID: "u1", Kind: KindTrialEnding, PeriodEnd: periodEnd}
	if ok, err := store.Claim(ctx, base); err != nil || !ok {
		t.Fatalf("base Claim = %v, %v", ok, err)
	}

	for name, c := range map[string]Claim{
		"other kind":       {UserID: "u1", Kind: KindAnnualRenewal, PeriodEnd: periodEnd},
		"changed end date": {UserID: "u1", Kind: KindTrialEnding, PeriodEnd: periodEnd.AddDate(1, 0, 0)},
	} {
		ok, err := store.Claim(ctx, c)
		if err != nil {
			t.Fatalf("%s: Claim: %v", name, err)
		}
		if !ok {
			t.Errorf("%s: Claim = false, want true (new key)", name)
		}
	}
}

func TestPostgresStore_Release_AllowsReclaim(t *testing.T) {
	ctx := context.Background()
	store, pool := newPGStore(t)
	seedUser(t, pool, "u1")
	claim := Claim{UserID: "u1", Kind: KindAnnualRenewal, PeriodEnd: periodEnd}
	if ok, err := store.Claim(ctx, claim); err != nil || !ok {
		t.Fatalf("Claim = %v, %v", ok, err)
	}

	if err := store.Release(ctx, claim); err != nil {
		t.Fatalf("Release: %v", err)
	}
	if n := reminderCount(t, pool, "u1"); n != 0 {
		t.Errorf("rows after Release = %d, want 0", n)
	}
	ok, err := store.Claim(ctx, claim)
	if err != nil {
		t.Fatalf("re-Claim: %v", err)
	}
	if !ok {
		t.Error("re-Claim after Release = false, want true")
	}
}

func TestPostgresStore_Record_StoresOutcome(t *testing.T) {
	ctx := context.Background()
	store, pool := newPGStore(t)
	seedUser(t, pool, "u1")
	claim := Claim{UserID: "u1", Kind: KindTrialEnding, PeriodEnd: periodEnd}
	if ok, err := store.Claim(ctx, claim); err != nil || !ok {
		t.Fatalf("Claim = %v, %v", ok, err)
	}
	sentAt := time.Date(2027, 2, 27, 9, 0, 0, 0, time.UTC)

	if err := store.Record(ctx, claim, "email+push", OutcomeSent, sentAt); err != nil {
		t.Fatalf("Record: %v", err)
	}

	var channel, outcome string
	var gotSent time.Time
	if err := pool.QueryRow(ctx,
		"SELECT channel, outcome, sent_at FROM subscription_reminders WHERE user_id = 'u1'",
	).Scan(&channel, &outcome, &gotSent); err != nil {
		t.Fatalf("read row: %v", err)
	}
	if channel != "email+push" || outcome != "sent" || !gotSent.Equal(sentAt) {
		t.Errorf("row = %q/%q/%v, want email+push/sent/%v", channel, outcome, gotSent, sentAt)
	}
}

func TestPostgresStore_Record_UnclaimedIsError(t *testing.T) {
	ctx := context.Background()
	store, pool := newPGStore(t)
	seedUser(t, pool, "u1")

	err := store.Record(ctx, Claim{UserID: "u1", Kind: KindTrialEnding, PeriodEnd: periodEnd}, "", OutcomeNoChannel, periodEnd)

	if !errors.Is(err, ErrNotClaimed) {
		t.Fatalf("Record on an unclaimed key: err = %v, want ErrNotClaimed", err)
	}
}

func TestPostgresStore_Claim_UnknownUserIsError(t *testing.T) {
	store, _ := newPGStore(t)

	_, err := store.Claim(context.Background(), Claim{UserID: "ghost", Kind: KindTrialEnding, PeriodEnd: periodEnd})

	if err == nil {
		t.Fatal("Claim for a missing user: want FK error, got nil")
	}
}

func TestPostgresStore_DeletingUserCascadesToReminders(t *testing.T) {
	ctx := context.Background()
	store, pool := newPGStore(t)
	seedUser(t, pool, "u1")
	seedUser(t, pool, "u2")
	for _, id := range []string{"u1", "u2"} {
		if ok, err := store.Claim(ctx, Claim{UserID: id, Kind: KindTrialEnding, PeriodEnd: periodEnd}); err != nil || !ok {
			t.Fatalf("Claim %s = %v, %v", id, ok, err)
		}
	}

	if _, err := pool.Exec(ctx, "DELETE FROM users WHERE user_id = 'u1'"); err != nil {
		t.Fatalf("delete user: %v", err)
	}

	if n := reminderCount(t, pool, "u1"); n != 0 {
		t.Errorf("u1 rows after erasure = %d, want 0", n)
	}
	if n := reminderCount(t, pool, "u2"); n != 1 {
		t.Errorf("u2 rows = %d, want 1 (untouched)", n)
	}
}

func TestPostgresStore_KindCheckConstraint(t *testing.T) {
	ctx := context.Background()
	_, pool := newPGStore(t)
	seedUser(t, pool, "u1")

	_, err := pool.Exec(ctx,
		"INSERT INTO subscription_reminders (user_id, kind, period_end) VALUES ('u1', 'bogus', now())")

	if err == nil {
		t.Fatal("insert with unknown kind: want CHECK violation, got nil")
	}
}
