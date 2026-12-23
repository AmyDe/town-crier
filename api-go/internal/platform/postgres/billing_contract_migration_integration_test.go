//go:build integration

package postgres_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

const insertIgnoredEvent = `INSERT INTO subscription_events (source, event_type, outcome, occurred_at)
	VALUES ('stripe', 'invoice.paid', 'ignored', now())`

func seedUserWithoutToken(t *testing.T, tx pgx.Tx, userID string) {
	t.Helper()
	if _, err := tx.Exec(context.Background(), `INSERT INTO users
		(user_id, push_enabled, digest_day, tier, last_active_at, last_active_at_epoch, version)
		VALUES ($1, true, 1, 'Free', now(), 0, 4)`, userID); err != nil {
		t.Fatalf("seed user %s: %v", userID, err)
	}
}

// rejected runs the statement in a savepoint so that the outer transaction
// stays usable.
func rejected(t *testing.T, tx pgx.Tx, stmt string) bool {
	t.Helper()
	ctx := context.Background()
	sp, err := tx.Begin(ctx)
	if err != nil {
		t.Fatalf("savepoint: %v", err)
	}
	_, execErr := sp.Exec(ctx, stmt)
	if err := sp.Rollback(ctx); err != nil {
		t.Fatalf("rollback savepoint: %v", err)
	}
	return execErr != nil
}

func TestMigration0069_IgnoredOutcomeAndAccountTokens(t *testing.T) {
	ctx := context.Background()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "users", "subscription_events")
	up, down := readMigrationSections(t, "0069_stripe_billing_contract.sql")

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })

	if _, err := tx.Exec(ctx, down); err != nil {
		t.Fatalf("Down 0069 to reach the 0068 schema: %v", err)
	}
	if !rejected(t, tx, insertIgnoredEvent) {
		t.Error("ignored outcome accepted before the migration")
	}
	seedUserWithoutToken(t, tx, "before-1")
	seedUserWithoutToken(t, tx, "before-2")
	const kept = "11111111-1111-4111-8111-111111111111"
	seedUserWithoutToken(t, tx, "has-token")
	if _, err := tx.Exec(ctx, `UPDATE users SET app_account_token = $1 WHERE user_id = 'has-token'`, kept); err != nil {
		t.Fatalf("seed token: %v", err)
	}

	if _, err := tx.Exec(ctx, up); err != nil {
		t.Fatalf("Up 0069: %v", err)
	}

	seedUserWithoutToken(t, tx, "after")
	var users, distinct int
	if err := tx.QueryRow(ctx, `SELECT count(*), count(DISTINCT app_account_token) FROM users`).Scan(&users, &distinct); err != nil {
		t.Fatalf("count tokens: %v", err)
	}
	if users != 4 || distinct != 4 {
		t.Errorf("users = %d, distinct tokens = %d, want 4 and 4", users, distinct)
	}
	var token string
	var version int
	if err := tx.QueryRow(ctx, `SELECT app_account_token::text, version FROM users WHERE user_id = 'has-token'`).Scan(&token, &version); err != nil {
		t.Fatalf("read token: %v", err)
	}
	if token != kept {
		t.Errorf("existing token = %q, want it unchanged", token)
	}
	if probe(t, tx, `SELECT EXISTS (SELECT 1 FROM users WHERE version <> 4)`) {
		t.Error("the backfill changed a profile version")
	}

	if _, err := tx.Exec(ctx, insertIgnoredEvent); err != nil {
		t.Fatalf("insert ignored event: %v", err)
	}
	if !rejected(t, tx, `INSERT INTO subscription_events (source, event_type, outcome, occurred_at)
		VALUES ('stripe', 'x', 'nonsense', now())`) {
		t.Error("unknown outcome accepted")
	}

	if _, err := tx.Exec(ctx, down); err != nil {
		t.Fatalf("Down 0069 with ignored rows present: %v", err)
	}
	if !probe(t, tx, `SELECT EXISTS (SELECT 1 FROM subscription_events WHERE outcome = 'ignored')`) {
		t.Error("Down removed audit rows")
	}
	if !rejected(t, tx, insertIgnoredEvent) {
		t.Error("ignored outcome accepted after Down")
	}
	seedUserWithoutToken(t, tx, "after-down")
	if !probe(t, tx, `SELECT app_account_token IS NULL FROM users WHERE user_id = 'after-down'`) {
		t.Error("token default still present after Down")
	}
	if _, err := tx.Exec(ctx, up); err != nil {
		t.Fatalf("Up 0069 after Down: %v", err)
	}
}
