package seocatalog

import (
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/authorities"
)

func stats(total int) AuthorityStats {
	return AuthorityStats{Total: total, Breakdown: []StateCount{{Count: total}}}
}

func auth(id int, name, areaType string) authorities.Authority {
	return authorities.Authority{ID: id, Name: name, AreaType: areaType}
}

func paths(c Catalog) []string {
	out := make([]string, len(c.Pages))
	for i, p := range c.Pages {
		out[i] = p.Path
	}
	return out
}

func TestBuildCatalog_SortOrderIsHubAuthoritiesTownsThenTownsIndex(t *testing.T) {
	t.Parallel()
	c, err := BuildCatalog(CatalogInput{
		Authorities: []authorities.Authority{
			auth(2, "Zeta", "English District"), auth(1, "Alpha", "English District"),
		},
		Towns: []Town{
			{Slug: "b-town", Name: "B Town", AuthorityID: 1, Lat: 51, Lng: 0},
			{Slug: "a-town", Name: "A Town", AuthorityID: 1, Lat: 51.1, Lng: 0},
		},
		AuthorityStats: map[string]AuthorityStats{"1": stats(20), "2": stats(10)},
		TownStats: map[TownKey]TownStats{
			{AuthorityCode: "1", Slug: "a-town"}: {Total: 10},
			{AuthorityCode: "1", Slug: "b-town"}: {Total: 10},
		},
	})
	if err != nil {
		t.Fatalf("BuildCatalog: %v", err)
	}
	want := []string{"", "alpha", "zeta", "alpha/a-town", "alpha/b-town", "towns"}
	if got := paths(c); !slices.Equal(got, want) {
		t.Errorf("paths = %v, want %v", got, want)
	}
	for i, p := range c.Pages {
		if p.SortOrder != i {
			t.Errorf("page %q sort order = %d, want %d", p.Path, p.SortOrder, i)
		}
	}
}

func TestBuildCatalog_NonQualifyingAreaTypeIsExcluded(t *testing.T) {
	t.Parallel()
	c, err := BuildCatalog(CatalogInput{
		Authorities:    []authorities.Authority{auth(1, "Greater Region", "English Region")},
		AuthorityStats: map[string]AuthorityStats{"1": stats(500)},
	})
	if err != nil {
		t.Fatalf("BuildCatalog: %v", err)
	}
	if got := paths(c); !slices.Equal(got, []string{"", "towns"}) {
		t.Errorf("paths = %v, want only hub and towns", got)
	}
}

func TestBuildCatalog_AuthorityPageCarriesChildrenSortedByName(t *testing.T) {
	t.Parallel()
	c, err := BuildCatalog(CatalogInput{
		Authorities: []authorities.Authority{auth(1, "Shire", "English District")},
		Towns: []Town{
			{Slug: "zed", Name: "Zed", AuthorityID: 1, Lat: 51, Lng: 0},
			{Slug: "abe", Name: "Abe", AuthorityID: 1, Lat: 51.2, Lng: 0},
		},
		AuthorityStats: map[string]AuthorityStats{"1": {Total: 30, AreaName: "Shire Council"}},
		TownStats: map[TownKey]TownStats{
			{AuthorityCode: "1", Slug: "zed"}: {Total: 10},
			{AuthorityCode: "1", Slug: "abe"}: {Total: 10},
		},
	})
	if err != nil {
		t.Fatalf("BuildCatalog: %v", err)
	}
	page := c.Pages[1]
	if page.DisplayName != "Shire Council" || page.AuthorityName != "Shire" {
		t.Errorf("names = (%q, %q), want (Shire Council, Shire)", page.DisplayName, page.AuthorityName)
	}
	want := []TownLink{{Name: "Abe", Slug: "abe"}, {Name: "Zed", Slug: "zed"}}
	if !slices.Equal(page.Children, want) {
		t.Errorf("children = %v, want %v", page.Children, want)
	}
	if page.Neighbours == nil || page.StatusBreakdown == nil {
		t.Error("JSON columns must be non-nil so they encode as []")
	}
}

func TestBuildCatalog_DuplicateTownPathKeepsFirst(t *testing.T) {
	t.Parallel()
	c, err := BuildCatalog(CatalogInput{
		Authorities: []authorities.Authority{auth(1, "Shire", "English District")},
		Towns: []Town{
			{Slug: "same", Name: "First", AuthorityID: 1, Lat: 51, Lng: 0},
			{Slug: "same", Name: "Second", AuthorityID: 1, Lat: 52, Lng: 0},
		},
		AuthorityStats: map[string]AuthorityStats{"1": stats(10)},
		TownStats:      map[TownKey]TownStats{{AuthorityCode: "1", Slug: "same"}: {Total: 10}},
	})
	if err != nil {
		t.Fatalf("BuildCatalog: %v", err)
	}
	var town *Page
	for i := range c.Pages {
		if c.Pages[i].Kind == KindTown {
			town = &c.Pages[i]
		}
	}
	if town == nil || town.DisplayName != "First" {
		t.Errorf("town page = %+v, want the first record", town)
	}
}

func TestBuildCatalog_RejectsAuthorityOwningTownsSlug(t *testing.T) {
	t.Parallel()
	_, err := BuildCatalog(CatalogInput{Authorities: []authorities.Authority{auth(1, "Towns", "English Region")}})
	if !errors.Is(err, ErrTownsSlugCollision) {
		t.Errorf("error = %v, want ErrTownsSlugCollision", err)
	}
}

func TestBuildCatalog_UnknownTownAuthorityFails(t *testing.T) {
	t.Parallel()
	_, err := BuildCatalog(CatalogInput{
		Towns:     []Town{{Slug: "lost", Name: "Lost", AuthorityID: 9}},
		TownStats: map[TownKey]TownStats{{AuthorityCode: "9", Slug: "lost"}: {Total: 10}},
	})
	if err == nil {
		t.Error("want an error for a published town with no authority")
	}
}

func TestSortStateCounts_CountThenStateWithNilLast(t *testing.T) {
	t.Parallel()
	s := func(v string) *string { return &v }
	got := []StateCount{{nil, 5}, {s("Undecided"), 5}, {s("Permitted"), 5}, {s("Rejected"), 9}}
	sortStateCounts(got)
	want := []StateCount{{s("Rejected"), 9}, {s("Permitted"), 5}, {s("Undecided"), 5}, {nil, 5}}
	for i := range want {
		if got[i].Count != want[i].Count || (got[i].AppState == nil) != (want[i].AppState == nil) ||
			(got[i].AppState != nil && *got[i].AppState != *want[i].AppState) {
			t.Fatalf("order = %+v, want %+v", got, want)
		}
	}
}

func tagSets(tags []string, count int) []TagSetCount {
	return []TagSetCount{{Tags: tags, Count: count}}
}

func tradeInput(work map[string][]TagSetCount) CatalogInput {
	return CatalogInput{
		Authorities:    []authorities.Authority{auth(1, "Alpha", "English District"), auth(2, "Beta", "English District")},
		AuthorityStats: map[string]AuthorityStats{"1": stats(20), "2": stats(20)},
		AuthorityWork:  work,
	}
}

func pageAt(t *testing.T, c Catalog, path string) (Page, bool) {
	t.Helper()
	for _, p := range c.Pages {
		if p.Path == path {
			return p, true
		}
	}
	return Page{}, false
}

func TestBuildCatalog_TradePageNeedsCoverageThresholdNationally(t *testing.T) {
	t.Parallel()
	c, err := BuildCatalog(tradeInput(map[string][]TagSetCount{
		"1": tagSets([]string{"trees"}, 6),
		"2": tagSets([]string{"trees"}, 4),
	}))
	if err != nil {
		t.Fatalf("BuildCatalog: %v", err)
	}
	page, ok := pageAt(t, c, "leads/tree-surgeons")
	if !ok || page.Kind != KindTrade || page.Total != 10 || page.DisplayName != "Tree surgeons" {
		t.Fatalf("trade page = %+v (found %v)", page, ok)
	}

	c, err = BuildCatalog(tradeInput(map[string][]TagSetCount{
		"1": tagSets([]string{"trees"}, 6),
		"2": tagSets([]string{"trees"}, 3),
	}))
	if err != nil {
		t.Fatalf("BuildCatalog: %v", err)
	}
	if _, ok := pageAt(t, c, "leads/tree-surgeons"); ok {
		t.Error("trade page published below the coverage threshold")
	}
	if _, ok := pageAt(t, c, "leads"); ok {
		t.Error("leads index published with no trade page")
	}
}

func TestBuildCatalog_OtherGroupNeverGetsAPageOrBreakdownRow(t *testing.T) {
	t.Parallel()
	c, err := BuildCatalog(tradeInput(map[string][]TagSetCount{"1": tagSets([]string{"other"}, 50)}))
	if err != nil {
		t.Fatalf("BuildCatalog: %v", err)
	}
	for _, p := range c.Pages {
		if p.Kind == KindTrade {
			t.Errorf("unexpected trade page %q", p.Path)
		}
		if len(p.TradeCounts) != 0 {
			t.Errorf("page %q has trade counts %v", p.Path, p.TradeCounts)
		}
	}
}

func TestBuildCatalog_ApplicationWithTwoTagsInOneGroupCountsOnce(t *testing.T) {
	t.Parallel()
	c, err := BuildCatalog(tradeInput(map[string][]TagSetCount{
		"1": tagSets([]string{"loft_dormer", "roof_works"}, 12),
	}))
	if err != nil {
		t.Fatalf("BuildCatalog: %v", err)
	}
	page, ok := pageAt(t, c, "leads/roofers-and-loft-converters")
	if !ok || page.Total != 12 {
		t.Fatalf("loft_roofers page = %+v (found %v), want total 12", page, ok)
	}
}

func TestBuildCatalog_AuthorityTradeCountsSortedCountThenGroupOrder(t *testing.T) {
	t.Parallel()
	c, err := BuildCatalog(tradeInput(map[string][]TagSetCount{
		"1": {
			{Tags: []string{"trees"}, Count: 5},
			{Tags: []string{"agricultural"}, Count: 9},
			{Tags: []string{"conservatory"}, Count: 5},
		},
	}))
	if err != nil {
		t.Fatalf("BuildCatalog: %v", err)
	}
	page, _ := pageAt(t, c, "alpha")
	var got []TradeCount
	got = append(got, page.TradeCounts...)
	want := []TradeCount{
		{Group: "agricultural_builders", Count: 9},
		{Group: "builders", Count: 5},
		{Group: "tree_surgeons", Count: 5},
		{Group: "window_door_installers", Count: 5},
	}
	if !slices.Equal(got, want) {
		t.Errorf("trade counts = %v, want %v", got, want)
	}
	beta, _ := pageAt(t, c, "beta")
	if beta.TradeCounts == nil || len(beta.TradeCounts) != 0 {
		t.Errorf("beta trade counts = %#v, want empty non-nil", beta.TradeCounts)
	}
}

func TestBuildCatalog_TownTradeCounts(t *testing.T) {
	t.Parallel()
	in := tradeInput(nil)
	in.Towns = []Town{{Slug: "abe", Name: "Abe", AuthorityID: 1, Lat: 51, Lng: 0}}
	in.TownStats = map[TownKey]TownStats{{AuthorityCode: "1", Slug: "abe"}: {Total: 10}}
	in.TownWork = map[TownKey][]TagSetCount{{AuthorityCode: "1", Slug: "abe"}: tagSets([]string{"solar_pv"}, 3)}
	c, err := BuildCatalog(in)
	if err != nil {
		t.Fatalf("BuildCatalog: %v", err)
	}
	page, _ := pageAt(t, c, "alpha/abe")
	if want := []TradeCount{{Group: "renewables", Count: 3}}; !slices.Equal(page.TradeCounts, want) {
		t.Errorf("town trade counts = %v, want %v", page.TradeCounts, want)
	}
}

func TestBuildCatalog_TradePageListsAtMostTwentyPublishedAuthorities(t *testing.T) {
	t.Parallel()
	in := CatalogInput{AuthorityStats: map[string]AuthorityStats{}, AuthorityWork: map[string][]TagSetCount{}}
	for i := 1; i <= 25; i++ {
		code := strconv.Itoa(i)
		in.Authorities = append(in.Authorities, auth(i, "Council "+string(rune('A'+i-1)), "English District"))
		in.AuthorityStats[code] = stats(20)
		in.AuthorityWork[code] = tagSets([]string{"trees"}, i)
	}
	in.Authorities = append(in.Authorities, auth(99, "Region", "English Region"))
	in.AuthorityStats["99"] = stats(500)
	in.AuthorityWork["99"] = tagSets([]string{"trees"}, 1000)
	c, err := BuildCatalog(in)
	if err != nil {
		t.Fatalf("BuildCatalog: %v", err)
	}
	page, ok := pageAt(t, c, "leads/tree-surgeons")
	if !ok {
		t.Fatal("no tree surgeons page")
	}
	if len(page.AuthorityCounts) != TradeTopAuthorities {
		t.Fatalf("authority counts = %d, want %d", len(page.AuthorityCounts), TradeTopAuthorities)
	}
	if first := page.AuthorityCounts[0]; first.Count != 25 || first.Name != "Council Y" || first.Slug != "council-y" {
		t.Errorf("first authority = %+v", first)
	}
	for _, a := range page.AuthorityCounts {
		if a.Slug == "region" {
			t.Error("unpublished authority listed")
		}
	}
	if page.Total != 325+1000 {
		t.Errorf("total = %d, want national sum", page.Total)
	}
}

func TestBuildCatalog_AuthorityCountsTieBreakByName(t *testing.T) {
	t.Parallel()
	c, err := BuildCatalog(tradeInput(map[string][]TagSetCount{
		"1": tagSets([]string{"trees"}, 5),
		"2": tagSets([]string{"trees"}, 5),
	}))
	if err != nil {
		t.Fatalf("BuildCatalog: %v", err)
	}
	page, _ := pageAt(t, c, "leads/tree-surgeons")
	want := []AuthorityCount{{Name: "Alpha", Slug: "alpha", Count: 5}, {Name: "Beta", Slug: "beta", Count: 5}}
	if !slices.Equal(page.AuthorityCounts, want) {
		t.Errorf("authority counts = %v, want %v", page.AuthorityCounts, want)
	}
}

func TestBuildCatalog_LeadsIndexListsPublishedTradesInGroupOrder(t *testing.T) {
	t.Parallel()
	c, err := BuildCatalog(tradeInput(map[string][]TagSetCount{
		"1": {{Tags: []string{"trees"}, Count: 11}, {Tags: []string{"agricultural"}, Count: 12}},
	}))
	if err != nil {
		t.Fatalf("BuildCatalog: %v", err)
	}
	leads, ok := pageAt(t, c, "leads")
	if !ok || leads.Kind != KindLeads {
		t.Fatalf("leads page = %+v (found %v)", leads, ok)
	}
	want := []TradeCount{{Group: "tree_surgeons", Count: 11}, {Group: "agricultural_builders", Count: 12}}
	if !slices.Equal(leads.TradeCounts, want) {
		t.Errorf("leads trade counts = %v, want %v", leads.TradeCounts, want)
	}
	wantPaths := []string{"", "alpha", "beta", "towns", "leads", "leads/tree-surgeons", "leads/agricultural-builders"}
	if got := paths(c); !slices.Equal(got, wantPaths) {
		t.Errorf("paths = %v, want %v", got, wantPaths)
	}
}

func TestBuildCatalog_RejectsAuthorityOwningLeadsSlug(t *testing.T) {
	t.Parallel()
	_, err := BuildCatalog(CatalogInput{Authorities: []authorities.Authority{auth(1, "Leads", "English Region")}})
	if !errors.Is(err, ErrLeadsSlugCollision) {
		t.Errorf("error = %v, want ErrLeadsSlugCollision", err)
	}
}
