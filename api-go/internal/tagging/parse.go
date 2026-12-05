package tagging

import (
	"encoding/json"
	"errors"
	"slices"
)

// ErrBadResponse reports a model response that cannot be read. The error never
// carries any part of the response.
var ErrBadResponse = errors.New("tagging: unreadable model response")

// ItemResult is the outcome for one description of a batch. When OK is false
// the model gave no result for it and the other fields are empty.
type ItemResult struct {
	OK        bool
	Tags      []string
	Dwellings int
}

type responseContent struct {
	Items []responseItem `json:"items"`
}

type responseItem struct {
	N         int      `json:"n"`
	Tags      []string `json:"tags"`
	Dwellings int      `json:"dwellings"`
}

// parseItems returns one result per batch position, so index i holds n = i+1.
func parseItems(content string, size int) ([]ItemResult, error) {
	var parsed responseContent
	if err := json.Unmarshal([]byte(content), &parsed); err != nil {
		return nil, ErrBadResponse
	}
	results := make([]ItemResult, size)
	for _, item := range parsed.Items {
		if item.N < 1 || item.N > size || results[item.N-1].OK {
			continue
		}
		results[item.N-1] = ItemResult{OK: true, Tags: knownTags(item.Tags), Dwellings: max(item.Dwellings, 0)}
	}
	return results, nil
}

func knownTags(answered []string) []string {
	allowed := LLMTags()
	var tags []string
	for _, tag := range answered {
		if slices.Contains(allowed, tag) && !slices.Contains(tags, tag) {
			tags = append(tags, tag)
		}
	}
	if len(tags) == 0 {
		return []string{otherTag}
	}
	return tags
}
