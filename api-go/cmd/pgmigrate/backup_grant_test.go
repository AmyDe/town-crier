package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/AmyDe/town-crier/api-go/internal/pgbackup"
)

func TestBuildBackupGrantSQL_SelectsEveryBackupTableAndVersion(t *testing.T) {
	t.Parallel()

	sql := buildBackupGrantSQL("towncrier_backup_reader")

	want := make([]string, 0, len(pgbackup.Tables)+2)
	want = append(want, `GRANT USAGE ON SCHEMA public TO "towncrier_backup_reader";`)
	for _, tb := range pgbackup.Tables {
		want = append(want, `GRANT SELECT ON "`+tb.Name+`" TO "towncrier_backup_reader";`)
	}
	want = append(want, `GRANT SELECT ON "goose_db_version" TO "towncrier_backup_reader";`)
	for _, w := range want {
		if !strings.Contains(sql, w) {
			t.Errorf("SQL missing %q\n---\n%s", w, sql)
		}
	}
}

func TestBuildBackupGrantSQL_GrantsNothingButSelectAndUsage(t *testing.T) {
	t.Parallel()

	sql := buildBackupGrantSQL("r")
	for _, banned := range []string{"INSERT", "UPDATE", "DELETE", "ALL TABLES", "DEFAULT PRIVILEGES"} {
		if strings.Contains(sql, banned) {
			t.Errorf("SQL contains %q\n---\n%s", banned, sql)
		}
	}
}

func TestBuildBackupGrantSQL_QuotesRoleIdentifier(t *testing.T) {
	t.Parallel()

	sql := buildBackupGrantSQL(`x"; DROP TABLE users; --`)
	if !strings.Contains(sql, `"x""; DROP TABLE users; --"`) {
		t.Errorf("role not safely quoted:\n%s", sql)
	}
}

type fakeBackupDB struct {
	roleExists bool
	existsErr  error
	execErr    error
	execs      []string
	missing    []string
	noUsage    bool
	verifyErr  error
}

func (f *fakeBackupDB) QueryRow(_ context.Context, sql string, _ ...any) pgx.Row {
	if strings.Contains(sql, "has_table_privilege") {
		return fakeRow{err: f.verifyErr, usage: !f.noUsage, missing: f.missing}
	}
	return fakeRow{exists: f.roleExists, err: f.existsErr}
}

func (f *fakeBackupDB) Exec(_ context.Context, sql string, _ ...any) (pgconn.CommandTag, error) {
	f.execs = append(f.execs, sql)
	return pgconn.CommandTag{}, f.execErr
}

type fakeRow struct {
	exists  bool
	err     error
	usage   bool
	missing []string
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	if len(dest) == 2 {
		*(dest[0].(*bool)) = r.usage
		*(dest[1].(*[]string)) = r.missing
		return nil
	}
	*(dest[0].(*bool)) = r.exists
	return nil
}

func TestGrantBackupRole_SkipsWhenRoleEmpty(t *testing.T) {
	t.Parallel()

	db := &fakeBackupDB{roleExists: true}
	if err := grantBackupRole(context.Background(), db, ""); err != nil {
		t.Fatalf("error = %v", err)
	}
	if len(db.execs) != 0 {
		t.Errorf("executed %d statements, want 0", len(db.execs))
	}
}

func TestGrantBackupRole_SkipsWhenRoleMissing(t *testing.T) {
	t.Parallel()

	db := &fakeBackupDB{roleExists: false}
	if err := grantBackupRole(context.Background(), db, "towncrier_backup_reader"); err != nil {
		t.Fatalf("error = %v", err)
	}
	if len(db.execs) != 0 {
		t.Errorf("executed %d statements, want 0", len(db.execs))
	}
}

func TestGrantBackupRole_AppliesGrantsWhenRoleExists(t *testing.T) {
	t.Parallel()

	db := &fakeBackupDB{roleExists: true}
	if err := grantBackupRole(context.Background(), db, "towncrier_backup_reader"); err != nil {
		t.Fatalf("error = %v", err)
	}
	if len(db.execs) != 1 || !strings.Contains(db.execs[0], `GRANT SELECT ON "users"`) {
		t.Errorf("execs = %v", db.execs)
	}
}

func TestGrantBackupRole_WrapsErrors(t *testing.T) {
	t.Parallel()

	boom := errors.New("boom")
	cases := map[string]*fakeBackupDB{
		"lookup": {existsErr: boom},
		"exec":   {roleExists: true, execErr: boom},
	}
	for name, db := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			if err := grantBackupRole(context.Background(), db, "r"); !errors.Is(err, boom) {
				t.Errorf("error = %v, want wrapping boom", err)
			}
		})
	}
}

func TestGrantBackupRole_FailsNamingEveryTableLackingSelect(t *testing.T) {
	t.Parallel()

	db := &fakeBackupDB{roleExists: true, missing: []string{"users", "watch_zones"}}
	err := grantBackupRole(context.Background(), db, "r")
	if err == nil {
		t.Fatal("error = nil, want missing-privilege error")
	}
	for _, want := range []string{"users", "watch_zones", "grant option", "pgbootstrap -backup"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}
}

func TestGrantBackupRole_FailsWhenSchemaUsageMissing(t *testing.T) {
	t.Parallel()

	db := &fakeBackupDB{roleExists: true, noUsage: true}
	err := grantBackupRole(context.Background(), db, "r")
	if err == nil || !strings.Contains(err.Error(), "schema public") {
		t.Errorf("error = %v, want schema public USAGE error", err)
	}
}

func TestGrantBackupRole_WrapsVerifyError(t *testing.T) {
	t.Parallel()

	boom := errors.New("boom")
	db := &fakeBackupDB{roleExists: true, verifyErr: boom}
	if err := grantBackupRole(context.Background(), db, "r"); !errors.Is(err, boom) {
		t.Errorf("error = %v, want wrapping boom", err)
	}
}
