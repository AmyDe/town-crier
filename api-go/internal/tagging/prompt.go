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
