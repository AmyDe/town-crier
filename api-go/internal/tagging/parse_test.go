package tagging

import (
	"errors"
	"reflect"
	"testing"
)

func TestParseItems(t *testing.T) {
	t.Parallel()

	ok := func(dwellings int, tags ...string) ItemResult {
		return ItemResult{OK: true, Tags: tags, Dwellings: dwellings}
	}
	failed := ItemResult{}

	tests := []struct {
		name    string
		content string
		size    int
		want    []ItemResult
	}{
		{
			name:    "maps results by n",
			content: `{"items":[{"n":2,"tags":["demolition"],"dwellings":0},{"n":1,"tags":["new_dwellings"],"dwellings":4}]}`,
			size:    2,
			want:    []ItemResult{ok(4, "new_dwellings"), ok(0, "demolition")},
		},
		{
			name:    "drops unknown and gate tags",
			content: `{"items":[{"n":1,"tags":["kitchen","solar_pv","conditions"],"dwellings":0}]}`,
			size:    1,
			want:    []ItemResult{ok(0, "solar_pv")},
		},
		{
			name:    "removes duplicate tags",
			content: `{"items":[{"n":1,"tags":["boundary","solar_pv","boundary"],"dwellings":0}]}`,
			size:    1,
			want:    []ItemResult{ok(0, "boundary", "solar_pv")},
		},
		{
			name:    "empty tag list becomes other",
			content: `{"items":[{"n":1,"tags":[],"dwellings":0},{"n":2,"tags":["nonsense"],"dwellings":0}]}`,
			size:    2,
			want:    []ItemResult{ok(0, "other"), ok(0, "other")},
		},
		{
			name:    "missing n fails that item only",
			content: `{"items":[{"n":1,"tags":["basement"],"dwellings":0},{"n":3,"tags":["basement"],"dwellings":0}]}`,
			size:    3,
			want:    []ItemResult{ok(0, "basement"), failed, ok(0, "basement")},
		},
		{
			name:    "ignores out of range and repeated n",
			content: `{"items":[{"n":0,"tags":["basement"],"dwellings":0},{"n":9,"tags":["basement"],"dwellings":0},{"n":1,"tags":["shopfront"],"dwellings":0},{"n":1,"tags":["basement"],"dwellings":7},{"tags":["basement"],"dwellings":0}]}`,
			size:    1,
			want:    []ItemResult{ok(0, "shopfront")},
		},
		{
			name:    "negative dwellings becomes zero",
			content: `{"items":[{"n":1,"tags":["new_dwellings"],"dwellings":-3}]}`,
			size:    1,
			want:    []ItemResult{ok(0, "new_dwellings")},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := parseItems(tt.content, tt.size)
			if err != nil {
				t.Fatalf("parseItems: %v", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("parseItems = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseItems_InvalidContentOmitsItFromTheError(t *testing.T) {
	t.Parallel()

	for _, content := range []string{"", "SECRET not json", `{"items":[{"n":"SECRET"}]}`, `{"items":[`} {
		_, err := parseItems(content, 1)
		if !errors.Is(err, ErrBadResponse) {
			t.Fatalf("parseItems(%q) error = %v, want ErrBadResponse", content, err)
		}
		if got := err.Error(); got != ErrBadResponse.Error() {
			t.Errorf("error %q carries more than the sentinel", got)
		}
	}
}
