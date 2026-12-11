package seocatalog

import (
	"slices"

	"github.com/AmyDe/town-crier/api-go/internal/tagging"
)

const otherGroupKey = "other"

var tradeSlugs = []struct{ group, slug string }{
	{"builders", "builders"},
	{"kitchen_bathroom", "kitchen-and-bathroom-fitters"},
	{"scaffolders", "scaffolders"},
	{"tree_surgeons", "tree-surgeons"},
	{"developers", "property-developers"},
	{"landscapers", "landscapers"},
	{"window_door_installers", "window-and-door-installers"},
	{"loft_roofers", "roofers-and-loft-converters"},
	{"shopfitters_signs", "shopfitters-and-sign-makers"},
	{"heritage", "heritage-specialists"},
	{"renewables", "solar-and-heat-pump-installers"},
	{"agricultural_builders", "agricultural-builders"},
	{"render_insulation", "renderers-and-insulation-installers"},
}

// TradeSlug returns the URL slug of a trade group's page, or "" when the group
// has no trade page (the "other" group and unknown keys).
func TradeSlug(group string) string {
	for _, t := range tradeSlugs {
		if t.group == group {
			return t.slug
		}
	}
	return ""
}

// TradeGroupForSlug returns the group key whose trade page lives at slug.
func TradeGroupForSlug(slug string) (string, bool) {
	for _, t := range tradeSlugs {
		if t.slug == slug {
			return t.group, true
		}
	}
	return "", false
}

// TradeGroupKeys returns the trade group keys in display order, without "other".
func TradeGroupKeys() []string {
	var keys []string
	for _, g := range tagging.Groups() {
		if g.Key != otherGroupKey {
			keys = append(keys, g.Key)
		}
	}
	return keys
}

// GroupsMatching returns, in display order, the trade groups that contain at
// least one of tags. Each group appears once however many of its tags match.
func GroupsMatching(tags []string) []string {
	var keys []string
	for _, g := range tagging.Groups() {
		if g.Key == otherGroupKey {
			continue
		}
		if slices.ContainsFunc(tags, func(tag string) bool { return slices.Contains(g.Tags, tag) }) {
			keys = append(keys, g.Key)
		}
	}
	return keys
}
