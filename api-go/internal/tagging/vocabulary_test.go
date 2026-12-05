package tagging

import (
	"slices"
	"strings"
	"testing"
)

var wantLLMTags = []string{
	"rear_side_extension", "conservatory", "front_extension_porch", "loft_dormer", "roof_works",
	"garage_conversion", "outbuilding", "basement", "new_dwellings", "flat_conversion",
	"change_of_use", "demolition", "windows_doors", "shopfront", "external_walls", "solar_pv",
	"heat_pump", "ev_charging", "battery_storage", "driveway_access", "boundary",
	"garden_landscaping", "internal_alterations", "commercial", "agricultural", "trees", "telecoms",
	"advertising", "other",
}

var wantGateOnlyTags = []string{"conditions", "amendment", "listed_building"}

func TestVocabulary_LLMTagsInOrder(t *testing.T) {
	t.Parallel()

	if got := LLMTags(); !slices.Equal(got, wantLLMTags) {
		t.Errorf("LLMTags() = %v, want %v", got, wantLLMTags)
	}
}

func TestVocabulary_AllTagsAreLLMTagsThenGateTags(t *testing.T) {
	t.Parallel()

	tags := Tags()
	keys := make([]string, 0, len(tags))
	for _, tag := range tags {
		keys = append(keys, tag.Key)
		if tag.Label == "" || strings.ContainsAny(tag.Label, "—–_") {
			t.Errorf("tag %q has unsuitable label %q", tag.Key, tag.Label)
		}
	}
	want := slices.Concat(wantLLMTags, wantGateOnlyTags)
	if !slices.Equal(keys, want) {
		t.Errorf("Tags() keys = %v, want %v", keys, want)
	}
}

func TestVocabulary_ListsEveryKeyOnce(t *testing.T) {
	t.Parallel()

	seen := map[string]bool{}
	for _, tag := range Tags() {
		if seen[tag.Key] {
			t.Errorf("tag %q is listed twice", tag.Key)
		}
		seen[tag.Key] = true
	}
	if len(LLMTags()) != 29 || len(seen) != 32 {
		t.Errorf("LLM tags = %d, all tags = %d, want 29 and 32", len(LLMTags()), len(seen))
	}
}

func TestVocabulary_Labels(t *testing.T) {
	t.Parallel()

	labels := map[string]string{}
	for _, tag := range Tags() {
		labels[tag.Key] = tag.Label
	}
	for key, want := range map[string]string{
		"rear_side_extension": "Rear and side extensions",
		"trees":               "Tree works",
		"telecoms":            "Telecoms",
		"advertising":         "Advertising and signs",
	} {
		if got := labels[key]; got != want {
			t.Errorf("%s label = %q, want %q", key, got, want)
		}
	}
}

func TestVocabulary_ReturnsCopies(t *testing.T) {
	t.Parallel()

	LLMTags()[0] = "mutated"
	Tags()[0].Key = "mutated"
	if LLMTags()[0] != "rear_side_extension" || Tags()[0].Key != "rear_side_extension" {
		t.Error("a caller mutated the vocabulary")
	}
}

func TestIsTag(t *testing.T) {
	t.Parallel()

	for _, key := range slices.Concat(wantLLMTags, wantGateOnlyTags) {
		if !IsTag(key) {
			t.Errorf("IsTag(%q) = false, want true", key)
		}
	}
	for _, key := range []string{"", "Trees", "kitchen"} {
		if IsTag(key) {
			t.Errorf("IsTag(%q) = true, want false", key)
		}
	}
}

func TestGate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		appType string
		tags    []string
		callLLM bool
	}{
		{"Trees", []string{"trees"}, false},
		{"Conditions", []string{"conditions"}, false},
		{"Amendment", []string{"amendment"}, false},
		{"Advertising", []string{"advertising"}, false},
		{"Telecoms", []string{"telecoms"}, false},
		{"Heritage", []string{"listed_building"}, true},
		{"Full", nil, true},
		{"Outline", nil, true},
		{"Other", nil, true},
		{"", nil, true},
		{"Something new", nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.appType, func(t *testing.T) {
			t.Parallel()

			tags, callLLM := Gate(tt.appType)
			if !slices.Equal(tags, tt.tags) || callLLM != tt.callLLM {
				t.Errorf("Gate(%q) = %v, %t, want %v, %t", tt.appType, tags, callLLM, tt.tags, tt.callLLM)
			}
		})
	}
}

func TestCurrentVersion(t *testing.T) {
	t.Parallel()

	if CurrentVersion != 1 {
		t.Errorf("CurrentVersion = %d, want 1", CurrentVersion)
	}
}
