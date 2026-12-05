package tagging

import (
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
		"trees: works to trees: felling, pruning, crown reduction",
		"telecoms: masts, antennas and other telecoms equipment",
		"advertising: advertisement signs, hoardings and illuminated signs",
	} {
		if !strings.Contains(prompt, "\n"+line+"\n") {
			t.Errorf("prompt lacks the line %q", line)
		}
	}
}
