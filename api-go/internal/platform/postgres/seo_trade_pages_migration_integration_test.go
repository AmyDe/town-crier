//go:build integration

package postgres_test

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

func TestMigration0065_DownRemovesTradeRowsAndColumnsThenUpRestores(t *testing.T) {
	ctx := context.Background()
	pool := pgtest.New(t)
	raw, err := os.ReadFile("migrations/0065_seo_trade_pages.sql")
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

	for _, stmt := range []string{
		`DELETE FROM seo_pages`,
		`INSERT INTO seo_pages (path, kind, display_name, sort_order) VALUES ('towns', 'towns', 'Towns', 0)`,
		`INSERT INTO seo_pages (path, kind, display_name, sort_order, trade_counts) VALUES ('leads/x', 'trade', 'X', 1, '[{"group":"builders","count":1}]')`,
	} {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			t.Fatalf("seed %q: %v", stmt, err)
		}
	}
	if _, err := tx.Exec(ctx, down); err != nil {
		t.Fatalf("Down: %v", err)
	}
	if probe(t, tx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'seo_pages' AND column_name = 'trade_counts')`) {
		t.Error("trade_counts still present after Down")
	}
	var rows int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM seo_pages`).Scan(&rows); err != nil || rows != 1 {
		t.Errorf("rows after Down = %d (err %v), want only the towns row", rows, err)
	}
	if _, err := tx.Exec(ctx, up); err != nil {
		t.Fatalf("Up after Down: %v", err)
	}
	if _, err := tx.Exec(ctx, `INSERT INTO seo_pages (path, kind, display_name, sort_order) VALUES ('leads', 'leads', 'L', 2)`); err != nil {
		t.Errorf("leads kind rejected after Up: %v", err)
	}
	var trades string
	if err := tx.QueryRow(ctx, `SELECT trade_counts::text FROM seo_pages WHERE path = 'leads'`).Scan(&trades); err != nil || trades != "[]" {
		t.Errorf("default trade_counts = %q (err %v), want []", trades, err)
	}
}
