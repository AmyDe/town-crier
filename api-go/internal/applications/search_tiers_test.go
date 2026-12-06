package applications

import (
	"reflect"
	"testing"
)

func TestSearchTiers_ReferenceTierOnlyForQueriesWithDigit(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		query string
		want  []string
	}{
		{"plain word", "extension", []string{searchTier2Query, searchTier3Query}},
		{"two words", "high street", []string{searchTier2Query, searchTier3Query}},
		{"reference", "25/09254", []string{searchTier1Query, searchTier2Query, searchTier3Query}},
		{"word and digit", "extension 2", []string{searchTier1Query, searchTier2Query, searchTier3Query}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tiers := searchTiers(tc.query, "pattern%", "114", -0.1, 51.5, 21, hiddenKeys{})

			got := make([]string, len(tiers))
			for i, tier := range tiers {
				got[i] = tier.sql
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("tier SQL = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSearchTiers_ArgsPerTier(t *testing.T) {
	t.Parallel()

	keys := hiddenKeys{codes: []string{"114"}, names: []string{"X/1"}}
	tiers := searchTiers("25/09254", "25/09254%", "114", -0.1, 51.5, 21, keys)

	want := [][]any{
		{-0.1, 51.5, "25/09254", "25/09254%", "114", 21, keys.codes, keys.names},
		{-0.1, 51.5, "25/09254", "114", 21, keys.codes, keys.names},
		{-0.1, 51.5, "25/09254", "114", 21, keys.codes, keys.names},
	}
	if len(tiers) != len(want) {
		t.Fatalf("got %d tiers, want %d", len(tiers), len(want))
	}
	for i := range want {
		if !reflect.DeepEqual(tiers[i].args, want[i]) {
			t.Errorf("tier %d args = %v, want %v", i+1, tiers[i].args, want[i])
		}
	}
}
