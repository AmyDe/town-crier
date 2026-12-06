//go:build integration

package addresshides_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/addresshides"
	"github.com/AmyDe/town-crier/api-go/internal/applications"
)

func explainNoSeqScan(t *testing.T, query string, args ...any) string {
	t.Helper()
	_, pool := newStore(t)
	ctx := context.Background()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("acquire: %v", err)
	}
	defer conn.Release()
	if _, err := conn.Exec(ctx, "SET enable_seqscan = off"); err != nil {
		t.Fatalf("disable seqscan: %v", err)
	}
	rows, err := conn.Query(ctx, "EXPLAIN (FORMAT TEXT) "+query, args...)
	if err != nil {
		t.Fatalf("EXPLAIN: %v", err)
	}
	defer rows.Close()
	var plan strings.Builder
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			t.Fatalf("scan plan: %v", err)
		}
		plan.WriteString(line + "\n")
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("read plan: %v", err)
	}
	return strings.ToLower(plan.String())
}

func TestPostgresStore_PostcodePreviewUsesBothIndexes(t *testing.T) {
	plan := explainNoSeqScan(t, addresshides.PreviewPostcodeQueryForTest, "ab1 2cd", "22")
	for _, idx := range []string{"applications_address_trgm", "applications_postcode_flat"} {
		if !strings.Contains(plan, idx) {
			t.Errorf("plan does not use %s:\n%s", idx, plan)
		}
	}
}

func TestPostgresStore_ListCountsUseIndexes(t *testing.T) {
	plan := explainNoSeqScan(t, addresshides.ListHidesQueryForTest)
	for _, idx := range []string{"applications_address_trgm", "applications_postcode_flat"} {
		if !strings.Contains(plan, idx) {
			t.Errorf("plan does not use %s:\n%s", idx, plan)
		}
	}
	if !strings.Contains(plan, "applications_authority_recent") && !strings.Contains(plan, "applications_pkey") {
		t.Errorf("exact-address count uses no authority_code index:\n%s", plan)
	}
}

func TestPostcodeCandidates_NeverDropAnExactMatch(t *testing.T) {
	_, pool := newStore(t)
	ctx := context.Background()
	seedAt(t, pool, 100, "COLUMN-ONLY", "22 Example Road", testPostcode)
	seedAt(t, pool, 100, "COLUMN-LOWER-SPACED", "22 Example Road", " ab1  2cd ")
	seedAt(t, pool, 100, "TEXT-ONLY", "22 Example Road, Testville AB1 2CD", "")
	seedAt(t, pool, 100, "NO-SPACE", "22 Example Road AB12CD", "")
	seedAt(t, pool, 100, "PUNCTUATION", "22 Example Road, AB1, 2CD", "")
	seedAt(t, pool, 100, "MIXED-CASE", "22 Example Road, Ab1-2cD", "")
	seedAt(t, pool, 100, "NOT-COVERED", "22 Example Road", otherPostcode)

	covers := applications.PostcodeRuleCovers("'ab1 2cd'::text", "'22'::text", "a.address", "a.postcode")
	candidates := applications.PostcodeCandidates("'ab1 2cd'::text", "a.address", "a.postcode")
	names := func(where string) []string {
		t.Helper()
		rows, err := pool.Query(ctx, "SELECT planit_name FROM applications a WHERE "+where+" ORDER BY 1")
		if err != nil {
			t.Fatalf("query: %v", err)
		}
		defer rows.Close()
		var out []string
		for rows.Next() {
			var n string
			if err := rows.Scan(&n); err != nil {
				t.Fatalf("scan: %v", err)
			}
			out = append(out, n)
		}
		return out
	}

	want := []string{"COLUMN-LOWER-SPACED", "COLUMN-ONLY", "MIXED-CASE", "NO-SPACE", "PUNCTUATION", "TEXT-ONLY"}
	if got := names(covers); !slices.Equal(got, want) {
		t.Fatalf("exact match = %v, want %v", got, want)
	}
	if dropped := names(covers + " AND NOT coalesce(" + candidates + ", false)"); len(dropped) != 0 {
		t.Errorf("candidate condition dropped %v", dropped)
	}
}
