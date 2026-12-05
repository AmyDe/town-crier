package tagging

import "strings"

const promptIntro = "You tag UK planning application descriptions by type of work. " +
	"The user message is a JSON array of items {n, text}. Answer with one result per item, with the same n.\n" +
	"- Tag the work the text describes, not the trade that would do it.\n" +
	"- Give several tags when several apply.\n" +
	"- Use `other` when nothing else fits.\n" +
	"- dwellings is the number of NEW dwellings the text states, 0 if none or not stated.\n" +
	"- [address] is a removed address.\n" +
	"Tags:\n"

var labellingRules = []string{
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

func systemPrompt() string {
	var b strings.Builder
	b.WriteString(promptIntro)
	for _, t := range llmVocabulary {
		b.WriteString(t.Key + ": " + t.definition + "\n")
	}
	b.WriteString("Rules:\n")
	for _, rule := range labellingRules {
		b.WriteString("- " + rule + "\n")
	}
	return b.String()
}
