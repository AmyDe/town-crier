package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AmyDe/town-crier/api-go/internal/pgbackup"
)

type backupGrantDB interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error)
}

// buildBackupGrantSQL returns SELECT-only grants for role on every table in
// pgbackup.Tables plus goose_db_version. All identifiers are quoted.
func buildBackupGrantSQL(role string) string {
	r := pgx.Identifier{role}.Sanitize()
	var b strings.Builder
	fmt.Fprintf(&b, "GRANT USAGE ON SCHEMA public TO %s;\n", r)
	for _, tb := range pgbackup.Tables {
		fmt.Fprintf(&b, "GRANT SELECT ON %s TO %s;\n", pgx.Identifier{tb.Name}.Sanitize(), r)
	}
	fmt.Fprintf(&b, "GRANT SELECT ON %s TO %s;\n", pgx.Identifier{"goose_db_version"}.Sanitize(), r)
	return b.String()
}

// grantBackupRole gives the backup reader role SELECT on the backup tables so a
// new pgbackup.Tables entry needs no manual pgbootstrap run. An empty role, or
// a role that does not exist on the server, is skipped rather than failed.
func grantBackupRole(ctx context.Context, db backupGrantDB, role string) error {
	if role == "" {
		fmt.Println("pgmigrate: backup grants skipped (no backup role configured)")
		return nil
	}

	var exists bool
	if err := db.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = $1)", role).Scan(&exists); err != nil {
		return fmt.Errorf("look up backup role %q: %w", role, err)
	}
	if !exists {
		fmt.Printf("pgmigrate: backup grants skipped (role %q does not exist)\n", role)
		return nil
	}

	if _, err := db.Exec(ctx, buildBackupGrantSQL(role)); err != nil {
		return fmt.Errorf("grant backup role %q: %w", role, err)
	}
	fmt.Printf("pgmigrate: backup grants applied — SELECT granted to %q\n", role)
	return nil
}

func grantBackupRoleOnDSN(ctx context.Context, dsn, role string) (err error) {
	if role == "" {
		return grantBackupRole(ctx, nil, role)
	}
	conn, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect for backup grants: %w", err)
	}
	defer func() {
		if cerr := conn.Close(ctx); cerr != nil && err == nil {
			err = fmt.Errorf("close backup grants connection: %w", cerr)
		}
	}()
	return grantBackupRole(ctx, conn, role)
}
