package applications

import (
	"strings"
	"testing"
)

func TestPublicQueries_FilterOnTheStoredFlagAndNeverReadAddressHides(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		query string
	}{
		{"search tier 1", searchTier1Query},
		{"search tier 2", searchTier2Query},
		{"search tier 3", searchTier3Query},
		{"near-point distance first page", findVisibleNearbyFirstPageQuery},
		{"near-point distance keyset page", findVisibleNearbyKeysetQuery},
		{"thin near-point distance first page", thinVisibleNearbyFirstQuery},
		{"thin near-point distance keyset page", thinVisibleNearbyKeysetQuery},
		{"near-point recent", pgRecentNearPointQuery},
		{"near-point recent since", pgRecentNearPointSinceQuery},
		{"thin near-point recent", thinRecentNearPointQuery},
		{"authority page", pgRecentByAuthorityQuery},
		{"town page", pgCatalogTownQuery},
		{"anonymous clusters", clusterQueryHead + "\n\t\tAND NOT hidden" + clusterQueryTail},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if strings.Contains(tc.query, "address_hides") {
				t.Errorf("query reads address_hides:\n%s", tc.query)
			}
			if !strings.Contains(tc.query, "NOT hidden") && !strings.Contains(tc.query, "NOT a.hidden") {
				t.Errorf("query has no NOT hidden filter:\n%s", tc.query)
			}
		})
	}
}

func TestSignedInQueries_DoNotFilterOnHidden(t *testing.T) {
	t.Parallel()

	for name, query := range map[string]string{
		"near-point distance first page":      findNearbyFirstPageQuery,
		"near-point distance keyset page":     findNearbyKeysetQuery,
		"thin near-point distance first page": thinNearbyFirstQuery,
		"thin near-point distance keyset":     thinNearbyKeysetQuery,
		"zone clusters":                       clusterQueryAllStatuses,
	} {
		if strings.Contains(query, "hidden") {
			t.Errorf("%s mentions hidden:\n%s", name, query)
		}
	}
}
