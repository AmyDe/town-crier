package tagging

import (
	"bufio"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"
)

const minEvalRows = 300

// The eval data is committed to a public repository and defines the model
// choice, so a missing file fails rather than skips.
func TestEvalData(t *testing.T) {
	t.Parallel()

	file, err := os.Open("testdata/eval.jsonl")
	if err != nil {
		t.Fatalf("open eval data: %v", err)
	}
	t.Cleanup(func() { _ = file.Close() })

	llmTags := LLMTags()
	rows := 0
	scanner := bufio.NewScanner(file)
	for line := 1; scanner.Scan(); line++ {
		if strings.TrimSpace(scanner.Text()) == "" {
			continue
		}
		var row struct {
			Text      string   `json:"text"`
			AppType   string   `json:"app_type"`
			Tags      []string `json:"tags"`
			Dwellings int      `json:"dwellings"`
		}
		decoder := json.NewDecoder(strings.NewReader(scanner.Text()))
		decoder.DisallowUnknownFields()
		if err := decoder.Decode(&row); err != nil {
			t.Fatalf("line %d: %v", line, err)
		}
		rows++
		if row.Text == "" {
			t.Errorf("line %d: text is empty", line)
		}
		if Redact(row.Text) != row.Text {
			t.Errorf("line %d: text is not redacted", line)
		}
		if _, callLLM := Gate(row.AppType); !callLLM {
			t.Errorf("line %d: app_type %q never reaches the model", line, row.AppType)
		}
		if len(row.Tags) == 0 {
			t.Errorf("line %d: no tags", line)
		}
		for _, tag := range row.Tags {
			if !slices.Contains(llmTags, tag) {
				t.Errorf("line %d: %q is not a model tag", line, tag)
			}
		}
		if row.Dwellings < 0 {
			t.Errorf("line %d: dwellings = %d", line, row.Dwellings)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("read eval data: %v", err)
	}
	if rows < minEvalRows {
		t.Errorf("rows = %d, want at least %d", rows, minEvalRows)
	}
}
