//go:build integration

package postgres_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

func readMigrationSections(t *testing.T, file string) (up, down string) {
	t.Helper()
	raw, err := os.ReadFile("migrations/" + file)
	if err != nil {
		t.Fatalf("read migration %s: %v", file, err)
	}
	up, down, ok := strings.Cut(string(raw), "-- +goose Down")
	if !ok {
		t.Fatalf("migration %s has no Down section", file)
	}
	return strings.Replace(up, "-- +goose Up", "", 1), down
}

func hiddenNames(t *testing.T, tx pgx.Tx, table string) []string {
	t.Helper()
	rows, err := tx.Query(context.Background(), "SELECT planit_name FROM "+table+" WHERE hidden ORDER BY 1")
	if err != nil {
		t.Fatalf("read hidden names from %s: %v", table, err)
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		t.Fatalf("collect hidden names from %s: %v", table, err)
	}
	return names
}

func seedPre0066(t *testing.T, tx pgx.Tx, syncOn bool) {
	t.Helper()
	ctx := context.Background()
	stmts := []string{
		`INSERT INTO applications (authority_code, planit_name, uid, area_name, area_id, address, postcode, location, last_different) VALUES
			('100', 'exact', 'u1', 'A', 100, 'The Old Mill, 3  High St.', NULL, ST_SetSRID(ST_MakePoint(-0.1, 51.5), 4326)::geography, now()),
			('200', 'exact-other-authority', 'u2', 'A', 200, 'The Old Mill, 3  High St.', NULL, ST_SetSRID(ST_MakePoint(-0.1, 51.5), 4326)::geography, now()),
			('100', 'pc-column', 'u3', 'A', 100, '22A Example Road', 'N1 1AA', ST_SetSRID(ST_MakePoint(-0.1, 51.5), 4326)::geography, now()),
			('100', 'pc-in-address', 'u4', 'A', 100, '22A Example Road, N1 1AA', NULL, ST_SetSRID(ST_MakePoint(-0.1, 51.5), 4326)::geography, now()),
			('100', 'pc-longer-number', 'u5', 'A', 100, '122A Example Road', 'N1 1AA', ST_SetSRID(ST_MakePoint(-0.1, 51.5), 4326)::geography, now()),
			('100', 'unrelated', 'u6', 'A', 100, '1 Other Street', 'ZZ9 9ZZ', ST_SetSRID(ST_MakePoint(-0.1, 51.5), 4326)::geography, now())`,
		`INSERT INTO application_locations (authority_code, planit_name, uid, area_id, location)
			SELECT authority_code, planit_name, uid, area_id, location FROM applications
			ON CONFLICT DO NOTHING`,
		`INSERT INTO address_hides (authority_code, address, address_key) VALUES ('100', 'The Old Mill, 3  High St.', address_key('The Old Mill, 3  High St.'))`,
		`INSERT INTO address_hides (postcode_key, number_key) VALUES ('n1 1aa', '22a')`,
	}
	if _, err := tx.Exec(ctx, `INSERT INTO read_path_control (id, thin_sync, updated_at) VALUES (true, false, now())
		ON CONFLICT (id) DO UPDATE SET thin_sync = false`); err != nil {
		t.Fatalf("seed read_path_control: %v", err)
	}
	for _, s := range stmts {
		if _, err := tx.Exec(ctx, s); err != nil {
			t.Fatalf("seed %q: %v", s, err)
		}
	}
	if syncOn {
		if _, err := tx.Exec(ctx, `UPDATE read_path_control SET thin_sync = true`); err != nil {
			t.Fatalf("enable thin_sync: %v", err)
		}
	}
}

func TestMigration0066And0067_FlagExactlyTheCoveredRowsInBothTables(t *testing.T) {
	want := []string{"exact", "pc-column", "pc-in-address"}
	for _, syncOn := range []bool{false, true} {
		name := "thin_sync off"
		if syncOn {
			name = "thin_sync on"
		}
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			pool := pgtest.New(t)
			pgtest.Truncate(t, pool, "applications", "application_locations", "address_hides", "read_path_control")
			up66, down66 := readMigrationSections(t, "0066_applications_hidden.sql")
			up67, _ := readMigrationSections(t, "0067_applications_hidden_backfill.sql")

			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatalf("begin: %v", err)
			}
			t.Cleanup(func() { _ = tx.Rollback(ctx) })

			if _, err := tx.Exec(ctx, down66); err != nil {
				t.Fatalf("Down 0066 to reach the 0065 schema: %v", err)
			}
			if probe(t, tx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name = 'applications' AND column_name = 'hidden')`) {
				t.Fatal("applications.hidden present at the 0065 schema")
			}
			seedPre0066(t, tx, syncOn)

			if _, err := tx.Exec(ctx, up66); err != nil {
				t.Fatalf("Up 0066: %v", err)
			}
			if got := hiddenNames(t, tx, "applications"); len(got) != 0 {
				t.Errorf("rows flagged by 0066 alone = %v, want none before the backfill", got)
			}
			if _, err := tx.Exec(ctx, up67); err != nil {
				t.Fatalf("Up 0067: %v", err)
			}
			for _, table := range []string{"applications", "application_locations"} {
				if got := hiddenNames(t, tx, table); !slices.Equal(got, want) {
					t.Errorf("%s hidden after backfill = %v, want %v", table, got, want)
				}
			}

			if _, err := tx.Exec(ctx, up67); err != nil {
				t.Fatalf("re-run 0067: %v", err)
			}
			for _, table := range []string{"applications", "application_locations"} {
				if got := hiddenNames(t, tx, table); !slices.Equal(got, want) {
					t.Errorf("%s hidden after re-running the backfill = %v, want %v", table, got, want)
				}
			}

			if _, err := tx.Exec(ctx, down66); err != nil {
				t.Fatalf("Down 0066 after Up: %v", err)
			}
			if probe(t, tx, `SELECT EXISTS (SELECT 1 FROM information_schema.columns WHERE table_name IN ('applications', 'application_locations') AND column_name = 'hidden')`) {
				t.Error("hidden column still present after Down")
			}
			if probe(t, tx, `SELECT EXISTS (SELECT 1 FROM pg_proc WHERE proname IN ('application_hidden', 'postcode_rule_covers', 'applications_set_hidden', 'reflag_rule_applications', 'address_hides_lock', 'address_hides_reflag'))`) {
				t.Error("hidden functions still present after Down")
			}
			if _, err := tx.Exec(ctx, up66); err != nil {
				t.Fatalf("Up 0066 after Down: %v", err)
			}
			if _, err := tx.Exec(ctx, up67); err != nil {
				t.Fatalf("Up 0067 after Down: %v", err)
			}
			for _, table := range []string{"applications", "application_locations"} {
				if got := hiddenNames(t, tx, table); !slices.Equal(got, want) {
					t.Errorf("%s hidden after Down and Up = %v, want %v", table, got, want)
				}
			}
		})
	}
}
