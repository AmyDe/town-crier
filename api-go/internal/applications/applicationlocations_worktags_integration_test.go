//go:build integration

package applications

import (
	"context"
	"slices"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func thinWorkTags(t *testing.T, pool *pgxpool.Pool, name string) []string {
	t.Helper()
	var tags []string
	err := pool.QueryRow(context.Background(),
		`SELECT work_tags FROM application_locations WHERE planit_name = $1`, name).Scan(&tags)
	if err != nil {
		t.Fatalf("read thin work_tags for %s: %v", name, err)
	}
	return tags
}

func TestApplicationLocationsTrigger_CopiesWorkTagsToThinTable(t *testing.T) {
	pool := thinPool(t)
	ctx := context.Background()
	setThinSync(t, pool, true)
	lon, lat := pt(-0.1, 51.5)

	insertLocRow(t, pool, locRow{code: "100", name: "A/1", uid: "u1", area: 7, lon: lon, lat: lat})
	if got := thinWorkTags(t, pool, "A/1"); got != nil {
		t.Fatalf("thin work_tags after insert = %v, want NULL", got)
	}

	if _, err := pool.Exec(ctx, `UPDATE applications SET work_tags = '{solar_pv,heat_pump}' WHERE planit_name = 'A/1'`); err != nil {
		t.Fatalf("tag application: %v", err)
	}
	if got, want := thinWorkTags(t, pool, "A/1"), []string{"solar_pv", "heat_pump"}; !slices.Equal(got, want) {
		t.Errorf("thin work_tags after tag update = %v, want %v", got, want)
	}

	if _, err := pool.Exec(ctx, `UPDATE applications SET work_tags = NULL WHERE planit_name = 'A/1'`); err != nil {
		t.Fatalf("clear tags: %v", err)
	}
	if got := thinWorkTags(t, pool, "A/1"); got != nil {
		t.Errorf("thin work_tags after clear = %v, want NULL", got)
	}
}
