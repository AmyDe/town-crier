//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

const checkViolation = "23514"

func insertGrant(ctx context.Context, tx pgx.Tx, source, externalID, revokeReason string) error {
	_, err := tx.Exec(ctx, `INSERT INTO subscription_grants
		(user_id, source, external_id, tier, billing_interval, status, period_end, revoke_reason, last_event_at, created_at, updated_at)
		VALUES ('u1', $1, $2, 'Pro', 'month', 'active', now(), NULLIF($3, ''), now(), now(), now())`,
		source, externalID, revokeReason)
	return err
}

func insertEvent(ctx context.Context, tx pgx.Tx, source string) error {
	_, err := tx.Exec(ctx, `INSERT INTO subscription_events (source, event_type, outcome, occurred_at)
		VALUES ($1, 't', 'applied', now())`, source)
	return err
}

// refusedByCheck runs fn in a savepoint and fails the test unless a CHECK refused it.
func refusedByCheck(t *testing.T, tx pgx.Tx, what string, fn func(pgx.Tx) error) {
	t.Helper()
	ctx := context.Background()
	sp, err := tx.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sp.Rollback(ctx) }()
	var pgErr *pgconn.PgError
	if err := fn(sp); !errors.As(err, &pgErr) || pgErr.Code != checkViolation {
		t.Errorf("%s: error = %v, want a check violation", what, err)
	}
}

func TestMigration0070_AcceptsGooglePlayAndKeepsItsRowsOnDown(t *testing.T) {
	ctx := context.Background()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "subscription_grants", "subscription_events")
	up, down := readMigrationSections(t, "0070_google_play_ledger.sql")

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })

	grants := []struct{ source, revokeReason string }{
		{"google", ""}, {"google_lifetime", ""}, {"stripe", "overlap_google"},
		{"apple", "overlap_apple"}, {"apple_lifetime", ""}, {"stripe_lifetime", ""}, {"offer_code", ""}, {"admin", ""},
	}
	for _, g := range grants {
		if err := insertGrant(ctx, tx, g.source, "after-up-"+g.source, g.revokeReason); err != nil {
			t.Fatalf("insert %s grant: %v", g.source, err)
		}
	}
	events := []string{"google", "apple", "stripe", "offer_code", "admin", "reconcile", "checkout", "overlap", "erasure", "backfill"}
	for _, source := range events {
		if err := insertEvent(ctx, tx, source); err != nil {
			t.Fatalf("insert %s event: %v", source, err)
		}
	}
	refusedByCheck(t, tx, "unknown grant source", func(sp pgx.Tx) error { return insertGrant(ctx, sp, "amazon", "x", "") })
	refusedByCheck(t, tx, "unknown event source", func(sp pgx.Tx) error { return insertEvent(ctx, sp, "amazon") })
	refusedByCheck(t, tx, "unknown revoke reason", func(sp pgx.Tx) error { return insertGrant(ctx, sp, "google", "y", "whim") })

	var indexed bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE indexname = 'subscription_grants_google_reconcile_idx')`).Scan(&indexed); err != nil || !indexed {
		t.Errorf("reconcile index present = %v, %v", indexed, err)
	}

	if _, err := tx.Exec(ctx, down); err != nil {
		t.Fatalf("Down with Google rows present: %v", err)
	}
	var kept, keptEvents int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM subscription_grants WHERE source IN ('google', 'google_lifetime')`).Scan(&kept); err != nil || kept != 2 {
		t.Errorf("Google grants after Down = %d, %v, want 2", kept, err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM subscription_events WHERE source = 'google'`).Scan(&keptEvents); err != nil || keptEvents != 1 {
		t.Errorf("Google events after Down = %d, %v, want 1", keptEvents, err)
	}
	refusedByCheck(t, tx, "google grant after Down", func(sp pgx.Tx) error { return insertGrant(ctx, sp, "google", "z", "") })
	refusedByCheck(t, tx, "google event after Down", func(sp pgx.Tx) error { return insertEvent(ctx, sp, "google") })
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM pg_indexes WHERE indexname = 'subscription_grants_google_reconcile_idx')`).Scan(&indexed); err != nil || indexed {
		t.Errorf("reconcile index after Down = %v, %v, want dropped", indexed, err)
	}

	if _, err := tx.Exec(ctx, "DELETE FROM subscription_grants; DELETE FROM subscription_events"); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, up); err != nil {
		t.Fatalf("Up after Down: %v", err)
	}
	if err := insertGrant(ctx, tx, "google", "again", ""); err != nil {
		t.Errorf("insert google grant after Up again: %v", err)
	}
}
