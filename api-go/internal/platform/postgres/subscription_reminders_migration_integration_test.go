//go:build integration

package postgres_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

const (
	remindersTableProbe  = "SELECT to_regclass('public.subscription_reminders') IS NOT NULL"
	autoRenewColumnProbe = `SELECT EXISTS (SELECT 1 FROM information_schema.columns
		WHERE table_name = 'users' AND column_name = 'subscription_auto_renew')`
)

func probe(t *testing.T, tx pgx.Tx, query string) bool {
	t.Helper()
	var ok bool
	if err := tx.QueryRow(context.Background(), query).Scan(&ok); err != nil {
		t.Fatalf("probe: %v", err)
	}
	return ok
}

func TestMigration0055_DownThenUp(t *testing.T) {
	ctx := context.Background()
	pool := pgtest.New(t)
	raw, err := os.ReadFile("migrations/0055_subscription_reminders.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	up, down, ok := strings.Cut(string(raw), "-- +goose Down")
	if !ok {
		t.Fatal("migration has no Down section")
	}
	up = strings.Replace(up, "-- +goose Up", "", 1)

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = tx.Rollback(ctx) })

	if !probe(t, tx, remindersTableProbe) || !probe(t, tx, autoRenewColumnProbe) {
		t.Fatal("0055 objects missing before Down")
	}
	if _, err := tx.Exec(ctx, down); err != nil {
		t.Fatalf("Down: %v", err)
	}
	if probe(t, tx, remindersTableProbe) || probe(t, tx, autoRenewColumnProbe) {
		t.Error("0055 objects still present after Down")
	}
	if _, err := tx.Exec(ctx, up); err != nil {
		t.Fatalf("Up after Down: %v", err)
	}
	if !probe(t, tx, remindersTableProbe) || !probe(t, tx, autoRenewColumnProbe) {
		t.Error("0055 objects missing after Up")
	}
	if _, err := tx.Exec(ctx, up); err != nil {
		t.Errorf("Up is not idempotent: %v", err)
	}
}
