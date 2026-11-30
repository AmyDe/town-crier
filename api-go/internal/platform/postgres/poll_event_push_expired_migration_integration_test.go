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

const pushExpiredMigrationVersion = 53

func TestPollEventPushExpiredMigration_UpDownUp(t *testing.T) {
	pool := pgtest.New(t)
	ctx := context.Background()
	pgtest.Truncate(t, pool, "poll_event")

	insert := func() error {
		_, err := pool.Exec(ctx, "INSERT INTO poll_event (at, kind, detail) VALUES (now(), 'push_expired', 3)")
		return err
	}
	count := func() int {
		var n int
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM poll_event WHERE kind = 'push_expired'").Scan(&n); err != nil {
			t.Fatalf("count: %v", err)
		}
		return n
	}

	if err := insert(); err != nil {
		t.Fatalf("insert push_expired after migration: %v", err)
	}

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

	if _, err := provider.DownTo(ctx, pushExpiredMigrationVersion-1); err != nil {
		t.Fatalf("down: %v", err)
	}
	if n := count(); n != 0 {
		t.Errorf("push_expired rows after down = %d, want 0", n)
	}
	if err := insert(); err == nil {
		t.Error("insert push_expired after down: want a check violation")
	}

	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("up after down: %v", err)
	}
	if err := insert(); err != nil {
		t.Fatalf("insert push_expired after re-up: %v", err)
	}
}
