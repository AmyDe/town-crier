package main

import (
	"regexp"
	"slices"

	"github.com/AmyDe/town-crier/api-go/internal/tagging"
)

// baselineRule predicts tag when every pattern matches the description.
type baselineRule struct {
	filter string
	tag    string
	all    []*regexp.Regexp
}

func rule(filter, tag string, patterns ...string) baselineRule {
	r := baselineRule{filter: filter, tag: tag}
	for _, p := range patterns {
		r.all = append(r.all, regexp.MustCompile(`(?i)`+p))
	}
	return r
}

// The removed watch-zone filters were Postgres full-text queries, so these
// regular expressions spell out their terms and stemmed forms. A term maps to a
// tag only where one tag is its clear equivalent: generic terms such as
// "extension", "conversion", "alteration" or "erection" on their own, and the
// fewer_notifications filter, have none.
var baselineRules = []baselineRule{
	rule("kitchen_extension", "rear_side_extension", `\bextensions?\b`, `\brear(?:s|ed|ing)?\b|\bsingle[\s-]+storey(?:s|ed)?\b`),
	rule("extensions_alterations", "conservatory", `\bconservator(?:y|ies)\b`),
	rule("extensions_alterations", "front_extension_porch", `\bporch(?:es)?\b`),
	rule("loft_extension", "loft_dormer", `\blofts?\b|\bdormers?\b|\bhips?[\s-]+\w+[\s-]+gables?\b|\broofs?[\s-]*spaces?\b`),
	rule("extensions_alterations", "garage_conversion", `\bgarage[\s-]+conversions?\b`),
	rule("extensions_alterations", "outbuilding", `\boutbuildings?\b|\bannex(?:e|es)?\b|\bgarden[\s-]+rooms?\b`),
	rule("house_builder", "basement", `\bbasements?\b`),
	rule("new_homes", "new_dwellings",
		`\b(?:erect(?:s|ed|ing|ions?)?|construct(?:s|ed|ing|ions?)?|(?:re)?develop(?:s|ed|ing|ments?)?|demolitions?)\b`,
		`\b(?:dwell(?:s|ings?)?|dwellinghouses?|hous(?:e|es|ed|ing)|apartments?|bungalows?)\b`),
	rule("new_homes", "new_dwellings", `\bnew[\s-]+build(?:s|ings?)?\b|\b(?:residential|self)[\s-]+develop(?:s|ed|ing|ments?)?\b`),
	rule("hmo_house_shares", "flat_conversion", `\bhmos?\b|\bmultiple[\s-]+occup\w*|\bclass[\s-]+c4\b`),
	rule("hmo_house_shares", "flat_conversion", `\bsui[\s-]+generis\b`, `\b(?:bedrooms?|occup\w*|lodg\w*)\b`),
	rule("house_builder", "demolition", `\bdemolitions?\b`),
	rule("extensions_alterations", "garden_landscaping", `\bverandas?\b|\bpergolas?\b`),
}

func (r baselineRule) matches(text string) bool {
	return !slices.ContainsFunc(r.all, func(p *regexp.Regexp) bool { return !p.MatchString(text) })
}

// baselineTags predicts tags the way the removed keyword filters would, in
// vocabulary order, with "other" when nothing matches.
func baselineTags(text string) []string {
	var tags []string
	for _, tag := range tagging.LLMTags() {
		if slices.ContainsFunc(baselineRules, func(r baselineRule) bool { return r.tag == tag && r.matches(text) }) {
			tags = append(tags, tag)
		}
	}
	if len(tags) == 0 {
		return []string{"other"}
	}
	return tags
}
