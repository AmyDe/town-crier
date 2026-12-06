//go:build integration

package applications

import (
	"context"
	"slices"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres/pgtest"
)

func TestHiddenKeysQuery_MatchesNotHiddenPredicate(t *testing.T) {
	pool := pgtest.New(t)
	pgtest.Truncate(t, pool, "applications", "address_hides")
	store := NewPostgresStore(pool)
	ctx := context.Background()

	seed := func(name string, areaID int, address, postcode string) {
		t.Helper()
		a := pgApp(name, areaID)
		a.Address = address
		if postcode != "" {
			a.Postcode = &postcode
		}
		if err := store.Upsert(ctx, a); err != nil {
			t.Fatalf("Upsert %s: %v", name, err)
		}
	}
	seed("EXACT-PLAIN", 100, "the old mill 3 high st", "")
	seed("EXACT-PUNCTUATED", 100, "The Old Mill, 3  High St.", "")
	seed("EXACT-UPPER", 100, "THE OLD MILL 3 HIGH ST", "")
	seed("EXACT-OTHER-AUTHORITY", 200, "The Old Mill, 3  High St.", "")
	seed("EXACT-NEAR-NUMBER", 100, "The Old Mill, 33 High St.", "")
	seed("PC-COLUMN", 100, "22A Example Road", "N1 1AA")
	seed("PC-COLUMN-LOWER-NOSPACE", 100, "22a Example Road", "n11aa")
	seed("PC-IN-ADDRESS", 100, "22A Example Road, N1 1AA", "")
	seed("PC-SPLIT-NUMBER", 100, "22 A Example Road", "N1 1AA")
	seed("PC-OTHER-AUTHORITY", 200, "22A Example Road", "N1 1AA")
	seed("PC-NO-LETTER", 100, "22 Example Road", "N1 1AA")
	seed("PC-LONGER-NUMBER", 100, "122A Example Road", "N1 1AA")
	seed("PC-NEAR-POSTCODE-COLUMN", 100, "22A Example Road", "EN1 1AA")
	seed("PC-NEAR-POSTCODE-ADDRESS", 100, "22A Example Road, EN1 1AA", "")
	seed("UNRELATED", 100, "1 Other Street", "ZZ9 9ZZ")

	if _, err := pool.Exec(ctx,
		"INSERT INTO address_hides (authority_code, address, address_key) VALUES ('100', $1, address_key($1))",
		"The Old Mill, 3  High St."); err != nil {
		t.Fatalf("seed exact rule: %v", err)
	}
	if _, err := pool.Exec(ctx,
		"INSERT INTO address_hides (postcode_key, number_key) VALUES ('n1 1aa', '22a')"); err != nil {
		t.Fatalf("seed postcode rule: %v", err)
	}

	keys, err := store.loadHiddenKeys(ctx)
	if err != nil {
		t.Fatalf("loadHiddenKeys: %v", err)
	}
	var got []string
	for i := range keys.codes {
		got = append(got, keys.codes[i]+"/"+keys.names[i])
	}
	slices.Sort(got)

	rows, err := pool.Query(ctx, "SELECT authority_code || '/' || planit_name FROM applications a WHERE NOT ("+NotHiddenPredicate+")")
	if err != nil {
		t.Fatalf("NotHiddenPredicate query: %v", err)
	}
	var want []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatalf("scan: %v", err)
		}
		want = append(want, k)
	}
	rows.Close()
	slices.Sort(want)

	if !slices.Equal(got, want) {
		t.Errorf("hidden keys = %v, NotHiddenPredicate excludes %v", got, want)
	}
	explicit := []string{
		"100/EXACT-PLAIN", "100/EXACT-PUNCTUATED", "100/EXACT-UPPER",
		"100/PC-COLUMN", "100/PC-COLUMN-LOWER-NOSPACE", "100/PC-IN-ADDRESS", "100/PC-SPLIT-NUMBER",
		"200/PC-OTHER-AUTHORITY",
	}
	if !slices.Equal(got, explicit) {
		t.Errorf("hidden keys = %v, want %v", got, explicit)
	}
}
