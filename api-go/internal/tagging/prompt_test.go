package tagging

import (
	"slices"
	"strings"
	"testing"
)

func TestSystemPrompt_DefinesEveryLLMTagOnItsOwnLine(t *testing.T) {
	t.Parallel()

	lines := strings.Split(systemPrompt(), "\n")
	for _, key := range LLMTags() {
		count := 0
		for _, line := range lines {
			if strings.HasPrefix(line, key+": ") {
				count++
			}
		}
		if count != 1 {
			t.Errorf("tag %q has %d definition lines, want 1", key, count)
		}
	}
}

func TestSystemPrompt_StatesTheRules(t *testing.T) {
	t.Parallel()

	prompt := systemPrompt()
	for _, want := range []string{
		"not the trade", "several", "`other`", "NEW dwellings", "0 if none or not stated", "[address]",
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt does not contain %q", want)
		}
	}
	for _, gate := range []string{"conditions:", "amendment:", "listed_building:"} {
		if strings.Contains(prompt, gate) {
			t.Errorf("prompt offers gate-only tag %q", gate)
		}
	}
}

func TestSystemPrompt_UsesTheOwnerDefinitions(t *testing.T) {
	t.Parallel()

	prompt := systemPrompt()
	for _, line := range []string{
		"new_dwellings: any work that creates new homes: new build, replacement dwelling, conversion, " +
			"change of use to homes, or subdivision into flats (set `dwellings`). " +
			"Use it with `change_of_use` or `flat_conversion` when those also apply",
		"demolition: demolition of a building",
		"trees: works to trees: felling, pruning, crown reduction",
		"telecoms: masts, antennas and other telecoms equipment",
		"advertising: advertisement signs, hoardings and illuminated signs",
	} {
		if !strings.Contains(prompt, "\n"+line+"\n") {
			t.Errorf("prompt lacks the line %q", line)
		}
	}
}

func TestSystemPrompt_WritesTheLabellingRulesAfterTheTags(t *testing.T) {
	t.Parallel()

	want := []string{
		"Tree works, telecoms equipment and advertisement signs get `trees`, `telecoms` or `advertising`, never `other`.",
		"A replacement dwelling is `new_dwellings` with dwellings 1.",
		"A conversion or change of use that creates homes is `new_dwellings` plus `change_of_use` or `flat_conversion`; dwellings is the number of new homes stated.",
		"An extension with no stated position on a house is `rear_side_extension`. Not for non-domestic buildings.",
		"`demolition` is for a whole building, including a detached garage or outbuilding, not for a conservatory, porch or extension.",
		"A porch at the side or rear is `front_extension_porch`. Chimney work is `roof_works`.",
		"Rooflights for a loft room are `loft_dormer`. Rooflights alone in an existing roof are `windows_doors`. Rooflights in a new extension add no tag.",
		"`driveway_access` covers access, driveway, dropped kerb, hardstanding and a new or enlarged car park, not 'associated parking' alone.",
		"Landscaping in a larger scheme, pergolas, tennis and padel courts are `garden_landscaping`. Roof terraces and balconies get no tag of their own.",
	}
	if !slices.Equal(labellingRules, want) {
		t.Errorf("labellingRules = %q, want %q", labellingRules, want)
	}

	_, afterTags, found := strings.Cut(systemPrompt(), "\n"+otherTag+": ")
	if !found {
		t.Fatal("prompt does not define the last tag")
	}
	_, rules, found := strings.Cut(afterTags, "\nRules:\n")
	if !found {
		t.Fatal("prompt has no Rules section after the tags")
	}
	if section := "- " + strings.Join(labellingRules, "\n- ") + "\n"; rules != section {
		t.Errorf("Rules section = %q, want %q", rules, section)
	}
}
