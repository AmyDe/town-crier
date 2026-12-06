//go:build integration

package applications

import (
	"context"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

const hiddenAddress = "The Old Mill, 3  High St."

func TestPostgresStore_PublicListsLeaveOutHiddenAddresses(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "applications", "address_hides", "seo_town_applications")
	store := NewPostgresStore(pool)
	ctx := context.Background()

	seed := func(name string, areaID int, address string, start time.Time) {
		t.Helper()
		a := pgApp(name, areaID)
		a.Address = address
		a.StartDate = &start
		if err := store.Upsert(ctx, a); err != nil {
			t.Fatalf("Upsert %s: %v", name, err)
		}
	}
	day := func(d int) time.Time { return time.Date(2026, 5, d, 0, 0, 0, 0, time.UTC) }
	seed("HIDDEN", 100, "the old mill 3 high st", day(10))
	seed("FIRST", 100, "12 Example Road", day(9))
	seed("SECOND", 100, "14 Example Road", day(8))
	seed("THIRD", 100, "16 Example Road", day(7))
	seed("SAME-ADDRESS-ELSEWHERE", 200, hiddenAddress, day(10))

	for rank, row := range [][2]string{{"100", "FIRST"}, {"100", "HIDDEN"}, {"100", "SECOND"}, {"200", "SAME-ADDRESS-ELSEWHERE"}} {
		if _, err := pool.Exec(ctx,
			"INSERT INTO seo_town_applications (path, rank, authority_code, planit_name) VALUES ('shire/alpha', $1, $2, $3)",
			rank+1, row[0], row[1]); err != nil {
			t.Fatalf("seed town list: %v", err)
		}
	}
	if _, err := pool.Exec(ctx,
		"INSERT INTO address_hides (authority_code, address, address_key) VALUES ('100', $1, address_key($1))",
		hiddenAddress); err != nil {
		t.Fatalf("seed hide: %v", err)
	}

	t.Run("authority list refills to the cap", func(t *testing.T) {
		got, err := store.RecentByAuthority(ctx, "100", 3)
		if err != nil {
			t.Fatalf("RecentByAuthority: %v", err)
		}
		assertNames(t, appNames(got), []string{"FIRST", "SECOND", "THIRD"})
	})

	t.Run("a hide does not reach another authority", func(t *testing.T) {
		got, err := store.RecentByAuthority(ctx, "200", 3)
		if err != nil {
			t.Fatalf("RecentByAuthority: %v", err)
		}
		assertNames(t, appNames(got), []string{"SAME-ADDRESS-ELSEWHERE"})
	})

	t.Run("precomputed town list leaves out the hidden application", func(t *testing.T) {
		got, err := store.CatalogTownApplications(ctx, "shire/alpha")
		if err != nil {
			t.Fatalf("CatalogTownApplications: %v", err)
		}
		assertNames(t, appNames(got), []string{"FIRST", "SECOND", "SAME-ADDRESS-ELSEWHERE"})
	})

	t.Run("the app reads still return it", func(t *testing.T) {
		got, found, err := store.GetByAuthorityAndName(ctx, "100", "HIDDEN")
		if err != nil || !found || got.Name != "HIDDEN" {
			t.Errorf("GetByAuthorityAndName = %q, %v, %v, want HIDDEN", got.Name, found, err)
		}
	})
}

func TestPostgresStore_PostcodeRuleHidesAnApplicationThatArrivesLater(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "applications", "address_hides")
	store := NewPostgresStore(pool)
	ctx := context.Background()

	if _, err := pool.Exec(ctx,
		"INSERT INTO address_hides (postcode_key, number_key) VALUES ('ab1 2cd', '22a')"); err != nil {
		t.Fatalf("seed rule: %v", err)
	}
	seed := func(name, address, postcode string, day int) {
		t.Helper()
		a := pgApp(name, 100)
		a.Address = address
		a.Postcode = &postcode
		start := time.Date(2026, 5, day, 0, 0, 0, 0, time.UTC)
		a.StartDate = &start
		if err := store.Upsert(ctx, a); err != nil {
			t.Fatalf("Upsert %s: %v", name, err)
		}
	}
	seed("LATER", "22A Example Road", "AB1 2CD", 10)
	seed("NO-LETTER", "22 Example Road", "AB1 2CD", 9)
	seed("OTHER-POSTCODE", "22A Example Road", "ZZ9 9ZZ", 8)

	got, err := store.RecentByAuthority(ctx, "100", 10)
	if err != nil {
		t.Fatalf("RecentByAuthority: %v", err)
	}
	assertNames(t, appNames(got), []string{"NO-LETTER", "OTHER-POSTCODE"})
}
