//go:build integration

package addresshides_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	testPostcode  = "AB1 2CD"
	otherPostcode = "ZZ9 9ZZ"
)

func seedAt(t *testing.T, pool *pgxpool.Pool, areaID int, name, address, postcode string) {
	t.Helper()
	seed(t, pool, areaID, name, address, nil, nil)
	var pc *string
	if postcode != "" {
		pc = &postcode
	}
	if _, err := pool.Exec(context.Background(),
		"UPDATE applications SET postcode = $1 WHERE planit_name = $2", pc, name); err != nil {
		t.Fatalf("set postcode %s: %v", name, err)
	}
}

func TestPostgresStore_PostcodeRuleMatching(t *testing.T) {
	store, pool := newStore(t)
	ctx := context.Background()
	seedAt(t, pool, 100, "PLAIN", "22 Example Road, Testville", testPostcode)
	seedAt(t, pool, 200, "OTHER-AUTHORITY", "22 Example Road", "ab12cd")
	seedAt(t, pool, 100, "POSTCODE-IN-TEXT", "22, Example Road, Testville AB1  2CD", "")
	seedAt(t, pool, 100, "POSTCODE-NO-SPACE-IN-TEXT", "22 Example Road ab12cd", "")
	seedAt(t, pool, 100, "LETTER", "22A Example Road", testPostcode)
	seedAt(t, pool, 100, "BIGGER", "122 Example Road", testPostcode)
	seedAt(t, pool, 100, "ELSEWHERE", "22 Example Road", otherPostcode)
	seedAt(t, pool, 100, "NEIGHBOUR", "24 Example Road", testPostcode)
	seedAt(t, pool, 100, "NO-POSTCODE", "22 Example Road", "")
	seedAt(t, pool, 100, "RANGE", "20-24 Example Road", testPostcode)

	tests := []struct {
		name, number string
		want         []string
	}{
		{"digits only", "22", []string{"OTHER-AUTHORITY", "PLAIN", "POSTCODE-IN-TEXT", "POSTCODE-NO-SPACE-IN-TEXT"}},
		{"digits and letter", "22a", []string{"LETTER"}},
		{"range is a known gap", "24", []string{"NEIGHBOUR", "RANGE"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := store.PreviewPostcode(ctx, "ab1 2cd", tt.number)
			if err != nil {
				t.Fatalf("PreviewPostcode: %v", err)
			}
			names := matchNames(got)
			slices.Sort(names)
			if !slices.Equal(names, tt.want) {
				t.Errorf("names = %v, want %v", names, tt.want)
			}
		})
	}

	t.Run("22a also covers a spaced letter", func(t *testing.T) {
		seedAt(t, pool, 100, "SPACED", "22 A Example Road", testPostcode)
		got, err := store.PreviewPostcode(ctx, "ab1 2cd", "22a")
		if err != nil {
			t.Fatalf("PreviewPostcode: %v", err)
		}
		names := matchNames(got)
		slices.Sort(names)
		if !slices.Equal(names, []string{"LETTER", "SPACED"}) {
			t.Errorf("names = %v, want [LETTER SPACED]", names)
		}
	})
}

func TestPostgresStore_AddPostcodeStoresARuleThatMatchesNothing(t *testing.T) {
	store, pool := newStore(t)
	ctx := context.Background()

	rule, created, err := store.AddPostcode(ctx, "ab1 2cd", "22a", "note")
	if err != nil {
		t.Fatalf("AddPostcode: %v", err)
	}
	if !created || rule.ID == 0 || rule.PostcodeKey != "ab1 2cd" || rule.NumberKey != "22a" ||
		rule.AuthorityCode != "" || rule.Address != "" || rule.Note != "note" {
		t.Fatalf("rule = %+v, created = %v", rule, created)
	}

	again, created, err := store.AddPostcode(ctx, "ab1 2cd", "22a", "other")
	if err != nil {
		t.Fatalf("AddPostcode duplicate: %v", err)
	}
	if created || again.ID != rule.ID || again.Note != "note" {
		t.Errorf("duplicate = %+v, created = %v, want the stored rule", again, created)
	}

	if matches, err := store.PreviewPostcode(ctx, "ab1 2cd", "22a"); err != nil || len(matches) != 0 {
		t.Fatalf("matches before the application exists = %v, %v", matches, err)
	}
	seedAt(t, pool, 100, "LATER", "22A Example Road", testPostcode)
	hidden, err := store.Hidden(ctx, "100", "22A Example Road", testPostcode)
	if err != nil || !hidden {
		t.Errorf("Hidden once the application exists = %v, %v, want true", hidden, err)
	}
}

func TestPostgresStore_HiddenByPostcodeRule(t *testing.T) {
	store, _ := newStore(t)
	ctx := context.Background()
	if _, _, err := store.AddPostcode(ctx, "ab1 2cd", "22", ""); err != nil {
		t.Fatalf("AddPostcode: %v", err)
	}

	tests := []struct {
		name, authority, address, postcode string
		want                               bool
	}{
		{"postcode column", "100", "22 Example Road", "AB1 2CD", true},
		{"any authority", "999", "22 Example Road", "ab12cd", true},
		{"postcode in the text", "100", "22 Example Road, Testville, ab1 2cd", "", true},
		{"other postcode", "100", "22 Example Road", otherPostcode, false},
		{"other number", "100", "24 Example Road", testPostcode, false},
		{"letter suffix", "100", "22A Example Road", testPostcode, false},
		{"longer number", "100", "122 Example Road", testPostcode, false},
		{"no postcode anywhere", "100", "22 Example Road", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := store.Hidden(ctx, tt.authority, tt.address, tt.postcode)
			if err != nil {
				t.Fatalf("Hidden: %v", err)
			}
			if got != tt.want {
				t.Errorf("Hidden(%q, %q, %q) = %v, want %v", tt.authority, tt.address, tt.postcode, got, tt.want)
			}
		})
	}
}

func TestPostgresStore_ListCountsPerKind(t *testing.T) {
	store, pool := newStore(t)
	ctx := context.Background()
	seedAt(t, pool, 100, "A", "22 Example Road", testPostcode)
	seedAt(t, pool, 100, "B", "22 Example Road", "")
	seedAt(t, pool, 100, "C", "22A Example Road", testPostcode)
	if _, _, err := store.Add(ctx, "100", "22 Example Road", ""); err != nil {
		t.Fatalf("Add: %v", err)
	}
	pcRule, _, err := store.AddPostcode(ctx, "ab1 2cd", "22", "")
	if err != nil {
		t.Fatalf("AddPostcode: %v", err)
	}

	got, err := store.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 2 || got[0].ID != pcRule.ID {
		t.Fatalf("list = %+v", got)
	}
	if got[0].PostcodeKey != "ab1 2cd" || got[0].NumberKey != "22" || got[0].MatchCount != 1 {
		t.Errorf("postcode rule = %+v, want 1 match (the blank-postcode row has none)", got[0])
	}
	if got[1].AuthorityCode != "100" || got[1].PostcodeKey != "" || got[1].MatchCount != 2 {
		t.Errorf("address rule = %+v, want 2 matches", got[1])
	}
}

func TestPostgresStore_RuleKindConstraints(t *testing.T) {
	_, pool := newStore(t)
	ctx := context.Background()

	bad := []struct{ name, sql string }{
		{"neither kind", "INSERT INTO address_hides (note) VALUES ('')"},
		{"both kinds", "INSERT INTO address_hides (authority_code, address, address_key, postcode_key, number_key) VALUES ('1','a','a','ab1 2cd','1')"},
		{"postcode without number", "INSERT INTO address_hides (postcode_key) VALUES ('ab1 2cd')"},
		{"address without key", "INSERT INTO address_hides (authority_code, address) VALUES ('1','a')"},
	}
	for _, tt := range bad {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := pool.Exec(ctx, tt.sql); err == nil || !strings.Contains(err.Error(), "address_hides_one_kind") {
				t.Errorf("err = %v, want address_hides_one_kind violation", err)
			}
		})
	}

	for _, key := range []string{"ab1.2cd", "ab1 2cd|x", "ab12cd"} {
		if _, err := pool.Exec(ctx, "INSERT INTO address_hides (postcode_key, number_key) VALUES ($1, '1')", key); err == nil ||
			!strings.Contains(err.Error(), "address_hides_keys_regex_safe") {
			t.Errorf("postcode key %q: err = %v, want address_hides_keys_regex_safe violation", key, err)
		}
	}
	if _, err := pool.Exec(ctx, "INSERT INTO address_hides (postcode_key, number_key) VALUES ('ab1 2cd', '1+')"); err == nil ||
		!strings.Contains(err.Error(), "address_hides_keys_regex_safe") {
		t.Errorf("number key: err = %v, want address_hides_keys_regex_safe violation", err)
	}

	const insert = "INSERT INTO address_hides (postcode_key, number_key) VALUES ('ab1 2cd', '22')"
	if _, err := pool.Exec(ctx, insert); err != nil {
		t.Fatalf("first insert: %v", err)
	}
	if _, err := pool.Exec(ctx, insert); err == nil || !strings.Contains(err.Error(), "address_hides_postcode_number_key") {
		t.Errorf("duplicate err = %v, want unique violation", err)
	}
}

func TestPostgresStore_PostcodeRuleDoesNotMatchLongerPostcodes(t *testing.T) {
	store, pool := newStore(t)
	ctx := context.Background()
	for _, rule := range [][2]string{{"n1 1aa", "22"}, {"e1 6an", "22"}, {"ab1 2cd", "22"}} {
		if _, _, err := store.AddPostcode(ctx, rule[0], rule[1], ""); err != nil {
			t.Fatalf("AddPostcode: %v", err)
		}
	}
	seedAt(t, pool, 100, "EN1-TEXT", "22 Example Road EN1 1AA", "")
	seedAt(t, pool, 100, "EN1-COLUMN", "22 Example Road", "EN1 1AA")
	seedAt(t, pool, 100, "SE1-TEXT", "22 Example Road SE1 6AN", "")
	seedAt(t, pool, 100, "N1-TEXT", "22 Example Road N1 1AA", "")
	seedAt(t, pool, 100, "TRAILING", "22 Example Road AB1 2CDX", "")
	seedAt(t, pool, 100, "LEADING", "22 Example Road XAB1 2CD", "")
	seedAt(t, pool, 100, "SPACED", "22 Example Road AB1 2CD", "")
	seedAt(t, pool, 100, "NO-SPACE", "22 Example Road AB12CD", "")

	for _, tt := range []struct {
		postcode string
		want     []string
	}{
		{"n1 1aa", []string{"N1-TEXT"}},
		{"e1 6an", nil},
		{"ab1 2cd", []string{"NO-SPACE", "SPACED"}},
	} {
		got, err := store.PreviewPostcode(ctx, tt.postcode, "22")
		if err != nil {
			t.Fatalf("PreviewPostcode: %v", err)
		}
		names := matchNames(got)
		slices.Sort(names)
		if !slices.Equal(names, tt.want) {
			t.Errorf("%s: names = %v, want %v", tt.postcode, names, tt.want)
		}
	}

	for _, tt := range []struct {
		name, address, postcode string
		want                    bool
	}{
		{"EN1 in text", "22 Example Road EN1 1AA", "", false},
		{"EN1 in column", "22 Example Road", "EN1 1AA", false},
		{"SE1 in text", "22 Example Road SE1 6AN", "", false},
		{"trailing letter", "22 Example Road AB1 2CDX", "", false},
		{"leading letter", "22 Example Road XAB1 2CD", "", false},
		{"no space", "22 Example Road AB12CD", "", true},
	} {
		got, err := store.Hidden(ctx, "100", tt.address, tt.postcode)
		if err != nil || got != tt.want {
			t.Errorf("Hidden %s = %v, %v, want %v", tt.name, got, err, tt.want)
		}
	}
}
