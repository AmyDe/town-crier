//go:build integration

package postgres_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

func TestMigration0063_CopiesWorkTagsToThinTable(t *testing.T) {
	ctx := context.Background()
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "applications", "application_locations", "read_path_control")

	raw, err := os.ReadFile("migrations/0063_application_locations_work_tags_gin.sql")
	if err != nil {
		t.Fatalf("read migration: %v", err)
	}
	_, afterUp, _ := strings.Cut(string(raw), "-- +goose Up")
	copySQL, _, ok := strings.Cut(afterUp, ";")
	if !ok || !strings.Contains(copySQL, "UPDATE application_locations") {
		t.Fatalf("first Up statement of 0063 is not the copy: %q", copySQL)
	}

	for _, stmt := range []string{
		`INSERT INTO applications (authority_code, planit_name, uid, area_name, area_id, location, work_tags, last_different) VALUES
			('100', 'tagged', 'u1', 'A', 100, ST_SetSRID(ST_MakePoint(-0.1, 51.5), 4326)::geography, '{solar_pv,heat_pump}', now()),
			('100', 'untagged', 'u2', 'A', 100, ST_SetSRID(ST_MakePoint(-0.1, 51.5), 4326)::geography, NULL, now())`,
		`INSERT INTO application_locations (authority_code, planit_name, uid, area_id, location)
			SELECT authority_code, planit_name, uid, area_id, location FROM applications`,
	} {
		if _, err := pool.Exec(ctx, stmt); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	for run := 1; run <= 2; run++ {
		tag, err := pool.Exec(ctx, copySQL)
		if err != nil {
			t.Fatalf("copy run %d: %v", run, err)
		}
		want := int64(1)
		if run == 2 {
			want = 0
		}
		if tag.RowsAffected() != want {
			t.Errorf("copy run %d updated %d rows, want %d", run, tag.RowsAffected(), want)
		}
	}

	var tags []string
	if err := pool.QueryRow(ctx, `SELECT work_tags FROM application_locations WHERE planit_name = 'tagged'`).Scan(&tags); err != nil {
		t.Fatalf("read tags: %v", err)
	}
	if want := []string{"solar_pv", "heat_pump"}; !slices.Equal(tags, want) {
		t.Errorf("thin work_tags = %v, want %v", tags, want)
	}
	var untagged *[]string
	if err := pool.QueryRow(ctx, `SELECT work_tags FROM application_locations WHERE planit_name = 'untagged'`).Scan(&untagged); err != nil || untagged != nil {
		t.Errorf("untagged row work_tags = %v (err %v), want NULL", untagged, err)
	}
}
