// Package tagging names the types of work a planning application describes,
// using a fixed tag vocabulary and an LLM for free-text descriptions.
package tagging

import "slices"

// CurrentVersion is the version of the tag vocabulary. Bump it when a tag or a
// definition changes, so that older results can be re-tagged.
const CurrentVersion = 1

// Tag is one vocabulary entry: a stable key and its English label.
type Tag struct {
	Key   string
	Label string
}

type llmTag struct {
	Tag
	definition string
}

const (
	treesTag          = "trees"
	telecomsTag       = "telecoms"
	advertisingTag    = "advertising"
	otherTag          = "other"
	conditionsTag     = "conditions"
	amendmentTag      = "amendment"
	listedBuildingTag = "listed_building"
)

var llmVocabulary = []llmTag{
	{Tag{"rear_side_extension", "Rear and side extensions"}, "rear or side extension, any storeys, wrap-around (not a conservatory or orangery)"},
	{Tag{"conservatory", "Conservatories and orangeries"}, "conservatory or orangery"},
	{Tag{"front_extension_porch", "Front extensions and porches"}, "front extension or porch"},
	{Tag{"loft_dormer", "Loft conversions and dormers"}, "loft conversion, dormer, hip-to-gable, rooflights for a loft room"},
	{Tag{"roof_works", "Roof works"}, "new or replacement roof, roof raise, change of roof shape (not solar panels alone)"},
	{Tag{"garage_conversion", "Garage conversions"}, "garage converted to living space"},
	{Tag{"outbuilding", "Outbuildings and garden rooms"}, "garden room, annexe, detached garage, shed, studio, summerhouse"},
	{Tag{"basement", "Basements and cellars"}, "basement or cellar excavation or conversion"},
	{Tag{"new_dwellings", "New homes"}, "any work that creates new homes: new build, replacement dwelling, conversion, change of use to homes, or subdivision into flats (set `dwellings`). Use it with `change_of_use` or `flat_conversion` when those also apply"},
	{Tag{"flat_conversion", "Flat conversions and house shares"}, "one building split into flats, or use as an HMO"},
	{Tag{"change_of_use", "Change of use"}, "change of use of land or a building"},
	{Tag{"demolition", "Demolition"}, "demolition of a building or a large part of one"},
	{Tag{"windows_doors", "Windows and doors"}, "replacement or new windows and doors (not shopfronts)"},
	{Tag{"shopfront", "Shopfronts"}, "new or replacement shopfront"},
	{Tag{"external_walls", "Render, cladding and wall insulation"}, "render, cladding, external wall insulation"},
	{Tag{"solar_pv", "Solar panels"}, "solar panels"},
	{Tag{"heat_pump", "Heat pumps"}, "air or ground source heat pump"},
	{Tag{"ev_charging", "Electric vehicle charging"}, "electric vehicle chargers"},
	{Tag{"battery_storage", "Battery storage"}, "battery energy storage"},
	{Tag{"driveway_access", "Driveways and vehicle access"}, "driveway, dropped kerb, hardstanding, new vehicle access"},
	{Tag{"boundary", "Fences, walls and gates"}, "fences, walls, gates"},
	{Tag{"garden_landscaping", "Patios, pools and landscaping"}, "patios, decking, terraces, swimming pools, hard and soft landscaping (not driveways or boundaries)"},
	{Tag{"internal_alterations", "Internal alterations"}, "internal works and layout changes, including internal works to a listed building"},
	{Tag{"commercial", "Commercial buildings"}, "new, extended or fitted-out shop, office, industrial or leisure building"},
	{Tag{"agricultural", "Farm buildings and agriculture"}, "farm buildings and agricultural works"},
	{Tag{treesTag, "Tree works"}, "works to trees: felling, pruning, crown reduction"},
	{Tag{telecomsTag, "Telecoms"}, "masts, antennas and other telecoms equipment"},
	{Tag{advertisingTag, "Advertising and signs"}, "advertisement signs, hoardings and illuminated signs"},
	{Tag{otherTag, "Other work"}, "none of the above"},
}

var gateOnlyVocabulary = []Tag{
	{conditionsTag, "Planning conditions"},
	{amendmentTag, "Amendments"},
	{listedBuildingTag, "Listed buildings"},
}

// Tags returns the whole vocabulary in display order: the LLM tags, then the
// tags that only the application type can give.
func Tags() []Tag {
	tags := make([]Tag, 0, len(llmVocabulary)+len(gateOnlyVocabulary))
	for _, t := range llmVocabulary {
		tags = append(tags, t.Tag)
	}
	return append(tags, gateOnlyVocabulary...)
}

// LLMTags returns the keys the model may answer with, in vocabulary order.
func LLMTags() []string {
	keys := make([]string, len(llmVocabulary))
	for i, t := range llmVocabulary {
		keys[i] = t.Key
	}
	return keys
}

// IsTag reports whether key belongs to the vocabulary.
func IsTag(key string) bool {
	return slices.ContainsFunc(Tags(), func(t Tag) bool { return t.Key == key })
}

// Gate returns the tags that an application type implies on its own, and
// whether the model must also read the description.
func Gate(appType string) (tags []string, callLLM bool) {
	switch appType {
	case "Trees":
		return []string{treesTag}, false
	case "Conditions":
		return []string{conditionsTag}, false
	case "Amendment":
		return []string{amendmentTag}, false
	case "Advertising":
		return []string{advertisingTag}, false
	case "Telecoms":
		return []string{telecomsTag}, false
	case "Heritage":
		return []string{listedBuildingTag}, true
	default:
		return nil, true
	}
}
