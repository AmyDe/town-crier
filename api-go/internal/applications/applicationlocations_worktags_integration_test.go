//go:build integration

package applications

import (
	"context"
	"errors"
	"slices"
	"strings"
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

type taggedApp struct {
	name string
	tags []string
}

var browseTagFixture = []taggedApp{
	{"T1", []string{"solar_pv"}},
	{"T2", []string{"heat_pump", "loft_dormer"}},
	{"T3", []string{"loft_dormer"}},
	{"T4", nil},
	{"T5", []string{"solar_pv", "heat_pump"}},
}

func seedBrowseTags(t *testing.T) (*pgxpool.Pool, []*PostgresStore) {
	t.Helper()
	pool := thinPool(t)
	setThinSync(t, pool, true)
	for i, a := range browseTagFixture {
		_, err := pool.Exec(context.Background(), `INSERT INTO applications
			(authority_code, planit_name, uid, area_name, area_id, app_state, start_date, location, work_tags, last_different)
			VALUES ('100', $1, 'uid-' || $1, 'Area', 100, 'Undecided', DATE '2026-01-01' + $2::int,
				ST_SetSRID(ST_MakePoint(-0.1278 + $2::int * 0.001, 51.5074), 4326)::geography, $3, now())`,
			a.name, i, a.tags)
		if err != nil {
			t.Fatalf("insert %s: %v", a.name, err)
		}
	}
	off := NewPostgresStore(pool)
	on := NewPostgresStore(pool).WithReadPath(fixedReadPath{list: true, mapOn: true})
	return pool, []*PostgresStore{off, on}
}

func sortedNames(apps []PlanningApplication) []string {
	names := make([]string, 0, len(apps))
	for _, a := range apps {
		names = append(names, a.Name)
	}
	slices.Sort(names)
	return names
}

func TestFindInZonePage_FiltersByWorkTags(t *testing.T) {
	_, stores := seedBrowseTags(t)
	ctx := context.Background()
	base := InZoneQuery{Latitude: 51.5074, Longitude: -0.1278, RadiusMetres: 5000, Sort: SortNewest, Limit: 50}

	cases := []struct {
		name string
		tags []string
		want []string
	}{
		{"no tags returns every row", nil, []string{"T1", "T2", "T3", "T4", "T5"}},
		{"one tag", []string{"solar_pv"}, []string{"T1", "T5"}},
		{"several tags match any", []string{"solar_pv", "loft_dormer"}, []string{"T1", "T2", "T3", "T5"}},
		{"tag nothing carries", []string{"demolition"}, []string{}},
	}
	for _, mode := range []string{"applications", "thin"} {
		store := stores[0]
		if mode == "thin" {
			store = stores[1]
		}
		for _, tc := range cases {
			for _, srt := range []Sort{SortDistance, SortNewest, SortOldest, SortStatus, SortRecentActivity} {
				q := base
				q.Sort, q.Tags, q.UserID = srt, tc.tags, "u"
				apps, _, err := store.FindInZonePage(ctx, q)
				if err != nil {
					t.Fatalf("%s/%s/%s: %v", mode, tc.name, srt, err)
				}
				if got := sortedNames(apps); !slices.Equal(got, tc.want) {
					t.Errorf("%s/%s/%s = %v, want %v", mode, tc.name, srt, got, tc.want)
				}
			}
		}
	}
}

func TestFindInBoundaryZonePage_FiltersByWorkTags(t *testing.T) {
	_, stores := seedBrowseTags(t)
	for i, store := range stores {
		for _, status := range []string{"", "Undecided"} {
			for _, srt := range []Sort{SortDistance, SortNewest, SortOldest, SortStatus, SortRecentActivity} {
				apps, _, err := store.FindInBoundaryZonePage(context.Background(), InBoundaryQuery{
					Latitude: 51.5074, Longitude: -0.1278, Boundary: squareBoundary(0.05),
					Sort: srt, Status: status, Tags: []string{"heat_pump"}, UserID: "u", Limit: 50,
				})
				if err != nil {
					t.Fatalf("store %d/%q/%s: %v", i, status, srt, err)
				}
				if got, want := sortedNames(apps), []string{"T2", "T5"}; !slices.Equal(got, want) {
					t.Errorf("store %d/%q/%s = %v, want %v", i, status, srt, got, want)
				}
			}
		}
	}
}

func TestFindInZonePage_TagFilterPagesWithItsCursor(t *testing.T) {
	_, stores := seedBrowseTags(t)
	ctx := context.Background()
	q := InZoneQuery{Latitude: 51.5074, Longitude: -0.1278, RadiusMetres: 5000, Sort: SortNewest, Tags: []string{"solar_pv", "loft_dormer"}, Limit: 3}

	for i, store := range stores {
		first, cursor, err := store.FindInZonePage(ctx, q)
		if err != nil || cursor == "" || len(first) != 3 {
			t.Fatalf("store %d first page = %v cursor %q err %v", i, sortedNames(first), cursor, err)
		}
		q2 := q
		q2.Cursor = cursor
		second, next, err := store.FindInZonePage(ctx, q2)
		if err != nil || next != "" {
			t.Fatalf("store %d second page: cursor %q err %v", i, next, err)
		}
		if got := append(sortedNames(first), sortedNames(second)...); len(got) != 4 {
			t.Errorf("store %d pages hold %v, want 4 rows", i, got)
		}

		q3 := q
		q3.Tags, q3.Cursor = []string{"solar_pv"}, cursor
		if _, _, err := store.FindInZonePage(ctx, q3); !errors.Is(err, ErrCursorFilterMismatch) {
			t.Errorf("store %d cursor under other tags: err = %v, want ErrCursorFilterMismatch", i, err)
		}
	}
}

func TestFindClusters_FilterByWorkTags(t *testing.T) {
	_, stores := seedBrowseTags(t)
	ctx := context.Background()
	for i, store := range stores {
		zone := ClusterQuery{
			Latitude: 51.5074, Longitude: -0.1278, RadiusMetres: 5000,
			West: bboxWest, South: bboxSouth, East: bboxEast, North: bboxNorth, GridSizeDegrees: 0.0001,
		}
		boundary := BoundaryClusterQuery{
			Boundary: squareBoundary(0.05),
			West:     bboxWest, South: bboxSouth, East: bboxEast, North: bboxNorth, GridSizeDegrees: 0.0001,
		}
		for _, status := range []string{"", "Undecided"} {
			for tags, want := range map[string]int{"": 5, "solar_pv": 2, "solar_pv,loft_dormer": 4} {
				var keys []string
				if tags != "" {
					keys = strings.Split(tags, ",")
				}
				z, b := zone, boundary
				z.Tags, z.Status, b.Tags, b.Status = keys, status, keys, status

				zc, err := store.FindClustersInZone(ctx, z)
				if err != nil {
					t.Fatalf("store %d zone %q %q: %v", i, status, tags, err)
				}
				bc, err := store.FindClustersInBoundary(ctx, b)
				if err != nil {
					t.Fatalf("store %d boundary %q %q: %v", i, status, tags, err)
				}
				if got := sumCounts(zc); got != want {
					t.Errorf("store %d zone status %q tags %q = %d, want %d", i, status, tags, got, want)
				}
				if got := sumCounts(bc); got != want {
					t.Errorf("store %d boundary status %q tags %q = %d, want %d", i, status, tags, got, want)
				}
			}
		}
	}
}

func TestFindInZonePages_TagFilterPagesEverySortToCompletion(t *testing.T) {
	_, stores := seedBrowseTags(t)
	ctx := context.Background()
	want := []string{"T1", "T2", "T3", "T5"}
	tags := []string{"solar_pv", "loft_dormer"}

	for i, store := range stores {
		for _, status := range []string{"", "Undecided"} {
			for _, srt := range []Sort{SortDistance, SortNewest, SortOldest, SortStatus, SortRecentActivity} {
				page := func(cursor string) ([]PlanningApplication, string, error) {
					return store.FindInZonePage(ctx, InZoneQuery{
						Latitude: 51.5074, Longitude: -0.1278, RadiusMetres: 5000,
						Sort: srt, Status: status, Tags: tags, UserID: "u", Limit: 2, Cursor: cursor,
					})
				}
				boundaryPage := func(cursor string) ([]PlanningApplication, string, error) {
					return store.FindInBoundaryZonePage(ctx, InBoundaryQuery{
						Latitude: 51.5074, Longitude: -0.1278, Boundary: squareBoundary(0.05),
						Sort: srt, Status: status, Tags: tags, UserID: "u", Limit: 2, Cursor: cursor,
					})
				}
				for shape, fetch := range map[string]func(string) ([]PlanningApplication, string, error){"circle": page, "boundary": boundaryPage} {
					var got []PlanningApplication
					cursor := ""
					for pages := 0; pages < 10; pages++ {
						apps, next, err := fetch(cursor)
						if err != nil {
							t.Fatalf("store %d/%s/%q/%s page %d: %v", i, shape, status, srt, pages, err)
						}
						got = append(got, apps...)
						if next == "" {
							break
						}
						cursor = next
					}
					if names := sortedNames(got); !slices.Equal(names, want) {
						t.Errorf("store %d/%s/%q/%s paged rows = %v, want %v", i, shape, status, srt, names, want)
					}
				}
			}
		}
	}
}
