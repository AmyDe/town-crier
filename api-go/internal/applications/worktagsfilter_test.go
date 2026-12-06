package applications

import (
	"slices"
	"strings"
	"testing"
)

func TestBuildZoneQuery_WorkTagsFilter(t *testing.T) {
	t.Parallel()
	base := InZoneQuery{Latitude: 51.5, Longitude: -0.1, RadiusMetres: 1000, Sort: SortNewest, Status: "Undecided", Limit: 10}
	tagged := base
	tagged.Tags = []string{"solar_pv", "heat_pump"}

	for _, table := range []string{"applications", thinTable} {
		t.Run(table, func(t *testing.T) {
			t.Parallel()
			plainQuery, plainArgs, err := buildZoneQueryOn(base, nil, table)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(plainQuery, "work_tags") {
				t.Errorf("query without tags mentions work_tags: %s", plainQuery)
			}
			if len(plainArgs) != 5 {
				t.Errorf("args without tags = %d, want 5", len(plainArgs))
			}

			query, args, err := buildZoneQueryOn(tagged, nil, table)
			if err != nil {
				t.Fatal(err)
			}
			if want := " AND work_tags && $6::text[]"; !strings.Contains(query, want) {
				t.Errorf("query = %s, want it to contain %q", query, want)
			}
			if got, _ := args[len(args)-1].([]string); !slices.Equal(got, tagged.Tags) {
				t.Errorf("last arg = %v, want the tags", args[len(args)-1])
			}
			if !strings.HasSuffix(query, "LIMIT $7") {
				t.Errorf("limit must stay last: %s", query)
			}
		})
	}
}

func TestBuildBoundaryZoneQuery_WorkTagsFilter(t *testing.T) {
	t.Parallel()
	base := InBoundaryQuery{Sort: SortNewest, Limit: 10}
	plain, _, err := buildBoundaryZoneQueryOn(base, "{}", nil, thinTable)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(plain, "work_tags") {
		t.Errorf("query without tags mentions work_tags: %s", plain)
	}
	base.Tags = []string{"solar_pv"}
	query, args, err := buildBoundaryZoneQueryOn(base, "{}", nil, thinTable)
	if err != nil {
		t.Fatal(err)
	}
	if want := " AND work_tags && $2::text[]"; !strings.Contains(query, want) {
		t.Errorf("query = %s, want it to contain %q", query, want)
	}
	if len(args) != 3 {
		t.Errorf("args = %d, want 3", len(args))
	}
}

func TestClusterQueries_WorkTagsFilter(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		build      func(status, tags bool) string
		unfiltered string
		byStatus   string
		tagParam   [2]string
	}{
		{"zone", zoneClusterQuery, clusterQueryAllStatuses, clusterQueryByStatus, [2]string{"$10", "$11"}},
		{"boundary", boundaryClusterQuery, boundaryClusterQueryAllStatuses, boundaryClusterQueryByStatus, [2]string{"$8", "$9"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.build(false, false); got != tc.unfiltered {
				t.Error("query without status or tags changed")
			}
			if got := tc.build(true, false); got != tc.byStatus {
				t.Error("query with status only changed")
			}
			want := func(p string) string { return "AND work_tags && " + p + "::text[]" }
			if got := tc.build(false, true); !strings.Contains(got, want(tc.tagParam[0])) {
				t.Errorf("tags only: want %s", want(tc.tagParam[0]))
			}
			got := tc.build(true, true)
			if !strings.Contains(got, "AND app_state = "+tc.tagParam[0]) || !strings.Contains(got, want(tc.tagParam[1])) {
				t.Errorf("status and tags: want app_state = %s then %s", tc.tagParam[0], want(tc.tagParam[1]))
			}
		})
	}
}

func TestPageCursor_TagsFilterMismatch(t *testing.T) {
	t.Parallel()
	if tagsKey(nil) != "" {
		t.Error("tagsKey(nil) must be empty so untagged cursors stay unchanged")
	}
	if tagsKey([]string{"a", "b"}) == tagsKey([]string{"a"}) {
		t.Error("different tag sets must give different keys")
	}
}
