//go:build integration

package applications

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

const anonHideAuthority = 100

func seedAnonHides(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := thinPool(t)
	pgtest.Truncate(t, pool, "applications", "address_hides")
	setThinSync(t, pool, true)
	ctx := context.Background()
	writer := NewPostgresStore(pool)

	seed := func(name, address, postcode string, metres float64) {
		t.Helper()
		a := at(pgApp(name, anonHideAuthority), metres)
		a.Address = address
		if postcode != "" {
			a.Postcode = &postcode
		}
		if err := writer.Upsert(ctx, a); err != nil {
			t.Fatalf("Upsert %s: %v", name, err)
		}
	}
	seed("HIDDEN-EXACT-1", "9 Hidden Lane", "", 10)
	seed("HIDDEN-POSTCODE-2", "22A Example Road", "AB1 2CD", 20)
	seed("VISIBLE-3", "12 Example Road", "AB1 2CD", 30)

	if _, err := pool.Exec(ctx,
		"INSERT INTO address_hides (authority_code, address, address_key) VALUES ('100', $1, address_key($1))",
		"9 Hidden Lane"); err != nil {
		t.Fatalf("seed exact rule: %v", err)
	}
	if _, err := pool.Exec(ctx,
		"INSERT INTO address_hides (postcode_key, number_key) VALUES ('ab1 2cd', '22a')"); err != nil {
		t.Fatalf("seed postcode rule: %v", err)
	}
	return pool
}

func anonHideStores(pool *pgxpool.Pool) map[string]*PostgresStore {
	return map[string]*PostgresStore{
		"applications": NewPostgresStore(pool),
		"thin":         NewPostgresStore(pool).WithReadPath(fixedReadPath{list: true, mapOn: true}),
	}
}

func TestAnonHides_NearPointDistanceSort(t *testing.T) {
	pool := seedAnonHides(t)
	ctx := context.Background()
	for mode, store := range anonHideStores(pool) {
		t.Run(mode, func(t *testing.T) {
			visible, _, err := store.FindVisibleNearbyPage(ctx, pgCentreLat, pgCentreLon, 1000, 10, "")
			if err != nil {
				t.Fatalf("FindVisibleNearbyPage: %v", err)
			}
			assertNames(t, appNames(visible), []string{"VISIBLE-3"})

			all, _, err := store.FindNearbyPage(ctx, pgCentreLat, pgCentreLon, 1000, 10, "")
			if err != nil {
				t.Fatalf("FindNearbyPage: %v", err)
			}
			assertNames(t, appNames(all), []string{"HIDDEN-EXACT-1", "HIDDEN-POSTCODE-2", "VISIBLE-3"})
		})
	}
}

func TestAnonHides_NearPointDistanceSortKeysetPage(t *testing.T) {
	pool := seedAnonHides(t)
	ctx := context.Background()
	for mode, store := range anonHideStores(pool) {
		t.Run(mode, func(t *testing.T) {
			first, next, err := store.FindVisibleNearbyPage(ctx, pgCentreLat, pgCentreLon, 1000, 1, "")
			if err != nil || next == "" {
				t.Fatalf("first page = %v, cursor %q, err %v, want one row and a cursor", appNames(first), next, err)
			}
			assertNames(t, appNames(first), []string{"VISIBLE-3"})
			rest, _, err := store.FindVisibleNearbyPage(ctx, pgCentreLat, pgCentreLon, 1000, 1, next)
			if err != nil {
				t.Fatalf("second page: %v", err)
			}
			assertNames(t, appNames(rest), []string{})
		})
	}
}

func TestAnonHides_NearPointRecentSort(t *testing.T) {
	pool := seedAnonHides(t)
	for mode, store := range anonHideStores(pool) {
		t.Run(mode, func(t *testing.T) {
			got, err := store.RecentNearPoint(context.Background(), pgCentreLat, pgCentreLon, 1000, 10)
			if err != nil {
				t.Fatalf("RecentNearPoint: %v", err)
			}
			assertNames(t, appNames(got), []string{"VISIBLE-3"})

			one, err := store.RecentNearPoint(context.Background(), pgCentreLat, pgCentreLon, 1000, 1)
			if err != nil {
				t.Fatalf("RecentNearPoint limit 1: %v", err)
			}
			assertNames(t, appNames(one), []string{"VISIBLE-3"})
		})
	}
}

func TestAnonHides_Search(t *testing.T) {
	pool := seedAnonHides(t)
	ctx := context.Background()
	store := NewPostgresStore(pool)
	for _, tc := range []struct {
		name  string
		query string
		want  []string
	}{
		{"address tier leaves out a postcode-covered neighbour", "Example Road", []string{"VISIBLE-3"}},
		{"address tier leaves out an exactly covered address", "9 Hidden Lane", []string{}},
		{"reference tier leaves out an exactly covered application", "uid-HIDDEN-EXACT-1", []string{}},
		{"reference tier leaves out a postcode-covered application", "uid-HIDDEN-POSTCODE-2", []string{}},
		{"reference tier keeps an uncovered application", "uid-VISIBLE-3", []string{"VISIBLE-3"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := store.Search(ctx, tc.query, "", pgCentreLat, pgCentreLon, 10)
			if err != nil {
				t.Fatalf("Search: %v", err)
			}
			assertNames(t, appNames(got), tc.want)
		})
	}
}

func TestAnonHides_SearchFillsToTheLimitWhenHiddenRowsAreNearer(t *testing.T) {
	pool := seedAnonHides(t)
	got, refine, err := NewPostgresStore(pool).Search(context.Background(), "Example Road", "", pgCentreLat, pgCentreLon, 1)
	if err != nil {
		t.Fatalf("Search: %v", err)
	}
	assertNames(t, appNames(got), []string{"VISIBLE-3"})
	if refine {
		t.Error("refine = true, want false: the only other match is hidden")
	}
}

func TestAnonHides_SignedInReadsStillReturnHiddenApplications(t *testing.T) {
	pool := seedAnonHides(t)
	ctx := context.Background()
	for mode, store := range anonHideStores(pool) {
		t.Run(mode, func(t *testing.T) {
			got, _, err := store.FindInZonePage(ctx, InZoneQuery{
				Latitude: pgCentreLat, Longitude: pgCentreLon, RadiusMetres: 1000, Sort: SortNewest, Limit: 10,
			})
			if err != nil {
				t.Fatalf("FindInZonePage: %v", err)
			}
			assertNames(t, appNames(got), []string{"HIDDEN-EXACT-1", "HIDDEN-POSTCODE-2", "VISIBLE-3"})
		})
	}
}

func clusterTotal(clusters []Cluster) int {
	n := 0
	for _, c := range clusters {
		n += c.Count
	}
	return n
}

func TestAnonHides_Clusters(t *testing.T) {
	pool := seedAnonHides(t)
	ctx := context.Background()
	for mode, store := range anonHideStores(pool) {
		t.Run(mode, func(t *testing.T) {
			q := ClusterQuery{
				Latitude: pgCentreLat, Longitude: pgCentreLon, RadiusMetres: 1000,
				West: pgCentreLon - 0.01, South: pgCentreLat - 0.01, East: pgCentreLon + 0.01, North: pgCentreLat + 0.01,
				GridSizeDegrees: 0.00001, CoalesceThresholdDegrees: 0.00001,
			}

			authed, err := store.FindClustersInZone(ctx, q)
			if err != nil {
				t.Fatalf("FindClustersInZone: %v", err)
			}
			if got := clusterTotal(authed); got != 3 {
				t.Errorf("default call counts %d applications, want 3", got)
			}

			q.ExcludeHidden = true
			anon, err := store.FindClustersInZone(ctx, q)
			if err != nil {
				t.Fatalf("FindClustersInZone excluding hidden: %v", err)
			}
			if got := clusterTotal(anon); got != 1 {
				t.Fatalf("excluding hidden counts %d applications, want 1", got)
			}
			if len(anon) != 1 || anon[0].Member == nil || anon[0].Member.Name != "VISIBLE-3" {
				t.Errorf("clusters = %+v, want the single point VISIBLE-3", anon)
			}
		})
	}
}
