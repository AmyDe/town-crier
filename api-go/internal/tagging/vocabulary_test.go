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

func TestGroups_InDisplayOrder(t *testing.T) {
	t.Parallel()

	keys := make([]string, 0, len(Groups()))
	for _, g := range Groups() {
		keys = append(keys, g.Key)
		if g.Label == "" || strings.ContainsAny(g.Label, "—–_") {
			t.Errorf("group %q has unsuitable label %q", g.Key, g.Label)
		}
	}
	want := []string{
		"builders", "kitchen_bathroom", "scaffolders", "tree_surgeons", "developers", "landscapers",
		"window_door_installers", "loft_roofers", "shopfitters_signs", "heritage", "renewables",
		"agricultural_builders", "render_insulation", "other",
	}
	if !slices.Equal(keys, want) {
		t.Errorf("Groups() keys = %v, want %v", keys, want)
	}
}

func TestGroups_EveryTagIsKnown(t *testing.T) {
	t.Parallel()

	for _, g := range Groups() {
		if len(g.Tags) == 0 {
			t.Errorf("group %q has no tags", g.Key)
		}
		for _, tag := range g.Tags {
			if !IsTag(tag) {
				t.Errorf("group %q names unknown tag %q", g.Key, tag)
			}
		}
	}
}

func TestGroups_KeysAreUniqueAndNeverTagKeysExceptOther(t *testing.T) {
	t.Parallel()

	seen := map[string]bool{}
	for _, g := range Groups() {
		if seen[g.Key] {
			t.Errorf("group key %q is duplicated", g.Key)
		}
		seen[g.Key] = true
		if IsTag(g.Key) && g.Key != otherTag {
			t.Errorf("group key %q equals a tag key; only the Other work group may", g.Key)
		}
	}
}

func TestGroups_RenewablesMembers(t *testing.T) {
	t.Parallel()

	got := ExpandGroups([]string{"renewables"})
	want := []string{"solar_pv", "heat_pump", "ev_charging", "battery_storage"}
	if !slices.Equal(got, want) {
		t.Errorf("ExpandGroups(renewables) = %v, want %v", got, want)
	}
}

func TestGroups_Members(t *testing.T) {
	t.Parallel()

	tests := []struct {
		key   string
		label string
		tags  []string
	}{
		{"builders", "Builders", []string{"rear_side_extension", "conservatory", "front_extension_porch", "loft_dormer", "garage_conversion", "outbuilding", "basement", "new_dwellings", "demolition"}},
		{"kitchen_bathroom", "Kitchen and bathroom fitters", []string{"rear_side_extension", "loft_dormer", "garage_conversion", "basement", "new_dwellings", "flat_conversion", "internal_alterations"}},
		{"scaffolders", "Scaffolders", []string{"rear_side_extension", "loft_dormer", "roof_works", "new_dwellings", "external_walls"}},
		{"tree_surgeons", "Tree surgeons", []string{"trees"}},
		{"developers", "Developers and investors", []string{"new_dwellings", "flat_conversion", "change_of_use", "demolition"}},
		{"landscapers", "Landscapers and driveway contractors", []string{"outbuilding", "driveway_access", "boundary", "garden_landscaping"}},
		{"window_door_installers", "Window, door and conservatory installers", []string{"conservatory", "front_extension_porch", "windows_doors"}},
		{"loft_roofers", "Roofers and loft converters", []string{"loft_dormer", "roof_works"}},
		{"shopfitters_signs", "Shopfitters and sign makers", []string{"shopfront", "commercial", "advertising"}},
		{"heritage", "Heritage and conservation specialists", []string{"listed_building"}},
		{"renewables", "Solar, heat pump and EV charger installers", []string{"solar_pv", "heat_pump", "ev_charging", "battery_storage"}},
		{"agricultural_builders", "Agricultural builders", []string{"agricultural"}},
		{"render_insulation", "Renderers and insulation installers", []string{"external_walls"}},
		{"other", "Other work", []string{"other"}},
	}
	labels := map[string]string{}
	for _, g := range Groups() {
		labels[g.Key] = g.Label
	}
	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			t.Parallel()

			if got := ExpandGroups([]string{tt.key}); !slices.Equal(got, tt.tags) {
				t.Errorf("ExpandGroups(%s) = %v, want %v", tt.key, got, tt.tags)
			}
			if labels[tt.key] != tt.label {
				t.Errorf("%s label = %q, want %q", tt.key, labels[tt.key], tt.label)
			}
		})
	}
}

func TestGroups_UngroupedTags(t *testing.T) {
	t.Parallel()

	ungrouped := []string{"telecoms", "conditions", "amendment"}
	grouped := map[string]bool{}
	for _, g := range Groups() {
		for _, tag := range g.Tags {
			grouped[tag] = true
		}
	}
	for _, tag := range Tags() {
		if want := !slices.Contains(ungrouped, tag.Key); grouped[tag.Key] != want {
			t.Errorf("tag %q in a group = %t, want %t", tag.Key, grouped[tag.Key], want)
		}
	}
}

func TestGroups_ReturnsACopy(t *testing.T) {
	t.Parallel()

	Groups()[0].Tags[0] = "mutated"
	if got := Groups()[0].Tags[0]; got == "mutated" {
		t.Error("Groups() exposes its backing array")
	}
}

func TestExpandGroups(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		groups []string
		want   []string
	}{
		{"nil", nil, nil},
		{"unknown ignored", []string{"removed_group"}, nil},
		{"duplicate groups deduplicated", []string{"heritage", "heritage"}, []string{"listed_building"}},
		{"unknown mixed with known", []string{"nope", "heritage"}, []string{"listed_building"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ExpandGroups(tc.groups); !slices.Equal(got, tc.want) {
				t.Errorf("ExpandGroups(%v) = %v, want %v", tc.groups, got, tc.want)
			}
		})
	}
}

func TestIsGroup(t *testing.T) {
	t.Parallel()

	if !IsGroup("renewables") {
		t.Error("IsGroup(renewables) = false")
	}
	if IsGroup("solar_pv") || IsGroup("") {
		t.Error("IsGroup accepted a non-group key")
	}
}

func TestNormalizeKeys_DeduplicatesInVocabularyOrder(t *testing.T) {
	t.Parallel()

	got := NormalizeTags([]string{"solar_pv", "conservatory", "solar_pv"})
	if want := []string{"conservatory", "solar_pv"}; !slices.Equal(got, want) {
		t.Errorf("NormalizeTags = %v, want %v", got, want)
	}
	gotG := NormalizeGroups([]string{"heritage", "builders", "heritage"})
	if want := []string{"builders", "heritage"}; !slices.Equal(gotG, want) {
		t.Errorf("NormalizeGroups = %v, want %v", gotG, want)
	}
	if NormalizeTags(nil) != nil || NormalizeGroups([]string{}) != nil {
		t.Error("empty input must normalise to nil")
	}
}
