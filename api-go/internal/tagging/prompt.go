package tagging

import "strings"

const promptRules = "You tag UK planning application descriptions by type of work. " +
	"The user message is a JSON array of items {n, text}. Answer with one result per item, with the same n.\n" +
	"- Tag the work the text describes, not the trade that would do it.\n" +
	"- Give several tags when several apply.\n" +
	"- Use `other` when nothing else fits.\n" +
	"- dwellings is the number of NEW dwellings the text states, 0 if none or not stated.\n" +
	"- [address] is a removed address.\n" +
	"Tags:\n"

func systemPrompt() string {
	var b strings.Builder
	b.WriteString(promptRules)
	for _, t := range llmVocabulary {
		b.WriteString(t.Key + ": " + t.definition + "\n")
	}
	return b.String()
}
