package seocatalog

import (
	"slices"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/tagging"
)

func TestTradeSlug_EveryGroupExceptOtherHasAUniqueSlug(t *testing.T) {
	t.Parallel()
	seen := map[string]string{}
	for _, g := range tagging.Groups() {
		slug := TradeSlug(g.Key)
		if g.Key == "other" {
			if slug != "" {
				t.Errorf("other has slug %q, want none", slug)
			}
			continue
		}
		if slug == "" {
			t.Errorf("group %q has no slug", g.Key)
			continue
		}
		if prev, dup := seen[slug]; dup {
			t.Errorf("slug %q used by %q and %q", slug, prev, g.Key)
		}
		seen[slug] = g.Key
		if got, ok := TradeGroupForSlug(slug); !ok || got != g.Key {
			t.Errorf("TradeGroupForSlug(%q) = (%q, %v), want (%q, true)", slug, got, ok, g.Key)
		}
	}
	if _, ok := TradeGroupForSlug("not-a-trade"); ok {
		t.Error("unknown slug resolved to a group")
	}
}

func TestTradeGroupKeys_ExcludesOtherInGroupOrder(t *testing.T) {
	t.Parallel()
	got := TradeGroupKeys()
	if slices.Contains(got, "other") || len(got) != len(tagging.Groups())-1 || got[0] != "builders" {
		t.Errorf("TradeGroupKeys = %v", got)
	}
}

func TestGroupsMatching_CountsAGroupOnceAndSkipsOther(t *testing.T) {
	t.Parallel()
	got := GroupsMatching([]string{"loft_dormer", "roof_works", "other"})
	want := []string{"builders", "kitchen_bathroom", "scaffolders", "loft_roofers"}
	if !slices.Equal(got, want) {
		t.Errorf("GroupsMatching = %v, want %v", got, want)
	}
	if got := GroupsMatching([]string{"other"}); len(got) != 0 {
		t.Errorf("other-only tags matched %v", got)
	}
}
