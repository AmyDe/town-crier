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
	for _, gate := range []string{"listed_building:", "telecoms:"} {
		if strings.Contains(prompt, gate) {
			t.Errorf("prompt offers gate tag %q", gate)
		}
	}
}
