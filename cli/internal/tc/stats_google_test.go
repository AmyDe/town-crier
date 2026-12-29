package tc

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestStats_GooglePlayPayers(t *testing.T) {
	t.Parallel()
	s := sampleStats()
	if err := json.Unmarshal([]byte(`{"stripe":2,"googlePlay":4}`), &s.Paying); err != nil {
		t.Fatal(err)
	}

	var sb strings.Builder
	renderStats(&sb, s, 15)

	if !strings.Contains(sb.String(), "  Paying (Google Play): 4\n") {
		t.Errorf("output missing the Google Play line:\n%s", sb.String())
	}
	if got := statsSummaryLine(s); !strings.Contains(got, "paying 15") {
		t.Errorf("headline should add App Store, Stripe and Google Play: %s", got)
	}
}

func TestStats_APIWithoutGooglePlayCountsNone(t *testing.T) {
	t.Parallel()
	s := sampleStats()

	var sb strings.Builder
	renderStats(&sb, s, 15)

	if strings.Contains(sb.String(), "Google Play") {
		t.Errorf("unexpected Google Play line:\n%s", sb.String())
	}
	if got := statsSummaryLine(s); !strings.Contains(got, "paying 9 ") {
		t.Errorf("headline = %s", got)
	}
}
