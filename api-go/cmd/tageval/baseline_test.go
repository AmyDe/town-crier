package main

import (
	"slices"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/tagging"
)

func TestBaselineTags(t *testing.T) {
	t.Parallel()

	tests := []struct {
		text string
		want []string
	}{
		{"Single storey rear extension", []string{"rear_side_extension"}},
		{"Single-storey side extensions", []string{"rear_side_extension"}},
		{"Two storey front extension", []string{"other"}},
		{"Loft conversion with rear dormers", []string{"loft_dormer"}},
		{"Hip-to-gable enlargement", []string{"loft_dormer"}},
		{"Hip to gable and works to the roof space", []string{"loft_dormer"}},
		{"Erection of two dwellings", []string{"new_dwellings"}},
		{"New-build offices", []string{"new_dwellings"}},
		{"Residential development of land", []string{"new_dwellings"}},
		{"Alterations to dwelling", []string{"other"}},
		{"Erection of a conservatory", []string{"conservatory"}},
		{"New porch", []string{"front_extension_porch"}},
		{"Garage conversion", []string{"garage_conversion"}},
		{"Annexe and garden room", []string{"outbuilding"}},
		{"Timber pergola", []string{"garden_landscaping"}},
		{"Excavation of basement", []string{"basement"}},
		{"Demolition of barn", []string{"demolition"}},
		{"Change of use to HMO", []string{"flat_conversion"}},
		{"House in multiple occupation", []string{"flat_conversion"}},
		{"Use as Class C4", []string{"flat_conversion"}},
		{"Sui generis use with 8 bedrooms", []string{"flat_conversion"}},
		{"Sui generis car wash", []string{"other"}},
		{"Installation of solar panels", []string{"other"}},
		{"Demolition of conservatory", []string{"conservatory", "demolition"}},
	}
	for _, tt := range tests {
		t.Run(tt.text, func(t *testing.T) {
			t.Parallel()

			if got := baselineTags(tt.text); !slices.Equal(got, tt.want) {
				t.Errorf("baselineTags(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}

func TestBaselineRules_UseModelTags(t *testing.T) {
	t.Parallel()

	for _, rule := range baselineRules {
		if !slices.Contains(tagging.LLMTags(), rule.tag) {
			t.Errorf("rule %s maps to %q, not a model tag", rule.filter, rule.tag)
		}
	}
}
