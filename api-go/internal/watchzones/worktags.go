package watchzones

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/AmyDe/town-crier/api-go/internal/tagging"
)

const (
	workTagInvalidCode         = "work_tag_invalid"
	workTagInvalidMessage      = "One or more work tags are not known."
	workTagGroupInvalidCode    = "work_tag_group_invalid"
	workTagGroupInvalidMessage = "One or more work tag groups are not known."
	workTagsRequireProCode     = "work_tags_require_pro"
	workTagsRequireProMessage  = "Work tag filters require a Pro subscription."
)

// validateWorkTagKeys returns the error code and message for the first unknown
// key, checking tags before groups. It returns an empty code when all keys are
// known.
func validateWorkTagKeys(tags, groups []string) (code, message string) {
	if slices.ContainsFunc(tags, func(k string) bool { return !tagging.IsTag(k) }) {
		return workTagInvalidCode, workTagInvalidMessage
	}
	if slices.ContainsFunc(groups, func(k string) bool { return !tagging.IsGroup(k) }) {
		return workTagGroupInvalidCode, workTagGroupInvalidMessage
	}
	return "", ""
}

// decodeKeyList maps a tri-state PATCH array field: absent gives nil, null
// gives a pointer to an empty list (clear), and an array gives its keys. Valid
// JSON that is not an array of strings returns an error.
func decodeKeyList(raw json.RawMessage) (*[]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	keys := []string{}
	if !bytes.Equal(raw, []byte("null")) {
		if err := json.Unmarshal(raw, &keys); err != nil {
			return nil, fmt.Errorf("decode key list: %w", err)
		}
	}
	return &keys, nil
}

func deref(p *[]string) []string {
	if p == nil {
		return nil
	}
	return *p
}

func emptyIfNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
