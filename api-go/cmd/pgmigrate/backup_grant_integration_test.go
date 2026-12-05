//go:build integration

package main

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AmyDe/town-crier/api-go/internal/pgbackup"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

func TestGrantBackupRole_RoleCanSelectBackupTablesButNotWrite(t *testing.T) {
	pool := pgtest.New(t)
	ctx := context.Background()
	const role = "tc_pgmigrate_backup_test"

	if _, err := pool.Exec(ctx, "DROP OWNED BY "+role); err != nil {
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42704" {
			t.Fatalf("pre-clean role: %v", err)
		}
	}
	if _, err := pool.Exec(ctx, "DROP ROLE IF EXISTS "+role); err != nil {
		t.Fatalf("drop role: %v", err)
	}
	if _, err := pool.Exec(ctx, "CREATE ROLE "+role+" NOLOGIN"); err != nil {
		t.Fatalf("create role: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), "DROP OWNED BY "+role)
		_, _ = pool.Exec(context.Background(), "DROP ROLE IF EXISTS "+role)
	})

	if err := grantBackupRole(ctx, pool, role); err != nil {
		t.Fatalf("grantBackupRole: %v", err)
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(conn.Release)
	if _, err := conn.Exec(ctx, "SET ROLE "+role); err != nil {
		t.Fatalf("set role: %v", err)
	}
	t.Cleanup(func() { _, _ = conn.Exec(context.Background(), "RESET ROLE") })

	for _, tb := range pgbackup.Tables {
		if _, err := conn.Exec(ctx, "SELECT count(*) FROM "+tb.Name); err != nil {
			t.Errorf("SELECT on %s should be allowed: %v", tb.Name, err)
		}
	}
	if _, err := conn.Exec(ctx, "SELECT max(version_id) FROM goose_db_version"); err != nil {
		t.Errorf("SELECT on goose_db_version should be allowed: %v", err)
	}

	denied := []string{
		"INSERT INTO notification_state (user_id, last_read_at) VALUES ('x', now())",
		"UPDATE users SET tier = 'pro'",
		"DELETE FROM users",
	}
	for _, q := range denied {
		_, err := conn.Exec(ctx, q)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("%q: error = %v, want permission denied (42501)", q, err)
		}
	}
}

func TestGrantBackupRole_MissingRoleIsSkipped(t *testing.T) {
	pool := pgtest.New(t)

	if err := grantBackupRole(context.Background(), pool, "tc_pgmigrate_no_such_role"); err != nil {
		t.Fatalf("grantBackupRole with missing role: %v", err)
	}
}
