//go:build integration

package postgres_test

import (
	"context"
	"io/fs"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

const dropFilterKeyMigrationVersion = 54

func TestDropWatchZonesFilterKeyMigration_UpDownUp(t *testing.T) {
	pool := pgtest.New(t)
	ctx := context.Background()

	assertFilterKeyColumn(ctx, t, pool, false)

	cfg, err := pgx.ParseConfig(postgres.DSNFromEnv())
	if err != nil {
		t.Fatalf("parse dsn: %v", err)
	}
	db := stdlib.OpenDB(*cfg)
	t.Cleanup(func() { _ = db.Close() })

	migrations, err := fs.Sub(os.DirFS("."), "migrations")
	if err != nil {
		t.Fatalf("sub migrations fs: %v", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations)
	if err != nil {
		t.Fatalf("new goose provider: %v", err)
	}

	t.Cleanup(func() {
		if _, err := provider.Up(ctx); err != nil {
			t.Errorf("restore schema: %v", err)
		}
	})

	if _, err := provider.DownTo(ctx, dropFilterKeyMigrationVersion-1); err != nil {
		t.Fatalf("down: %v", err)
	}
	assertFilterKeyColumn(ctx, t, pool, true)

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("up after down: %v", err)
	}
	assertFilterKeyColumn(ctx, t, pool, false)
}

func assertFilterKeyColumn(ctx context.Context, t *testing.T, q queryRower, wantPresent bool) {
	t.Helper()

	var columns int
	if err := q.QueryRow(ctx, `SELECT count(*) FROM information_schema.columns
		WHERE table_name = 'watch_zones' AND column_name = 'filter_key'`).Scan(&columns); err != nil {
		t.Fatalf("count columns: %v", err)
	}
	if got := columns == 1; got != wantPresent {
		t.Errorf("watch_zones.filter_key present = %v, want %v", got, wantPresent)
	}
}
