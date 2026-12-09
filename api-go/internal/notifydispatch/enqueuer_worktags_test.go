package notifydispatch

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

func TestEnqueuer_ZoneTagFilter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		tier       profiles.SubscriptionTier
		zoneTags   []string
		zoneGroups []string
		appTags    []string
		wantRecord bool
	}{
		{"pro, disjoint tags skip", profiles.TierPro, []string{"solar_pv"}, nil, []string{"rear_side_extension"}, false},
		{"pro, overlapping tags alert", profiles.TierPro, []string{"solar_pv"}, nil, []string{"solar_pv", "rear_side_extension"}, true},
		{"pro, untagged app is excluded", profiles.TierPro, []string{"solar_pv"}, nil, nil, false},
		{"pro, untagged app with group filter is excluded", profiles.TierPro, nil, []string{"renewables"}, nil, false},
		{"pro, untagged app with no filter alerts", profiles.TierPro, nil, nil, nil, true},
		{"free tier ignores filter for untagged app", profiles.TierFree, []string{"solar_pv"}, nil, nil, true},
		{"pro, empty tag list is tagged and skips", profiles.TierPro, []string{"solar_pv"}, nil, []string{}, false},
		{"personal tier ignores the filter", profiles.TierPersonal, []string{"solar_pv"}, nil, []string{"rear_side_extension"}, true},
		{"free tier ignores the filter", profiles.TierFree, []string{"solar_pv"}, nil, []string{"rear_side_extension"}, true},
		{"no filter alerts", profiles.TierPro, nil, nil, []string{"rear_side_extension"}, true},
		{"group matches member tag", profiles.TierPro, nil, []string{"renewables"}, []string{"heat_pump"}, true},
		{"group skips non-member tag", profiles.TierPro, nil, []string{"renewables"}, []string{"loft_dormer"}, false},
		{"unknown group alone alerts", profiles.TierPro, nil, []string{"removed_group"}, []string{"loft_dormer"}, true},
		{"unknown group plus tag still filters", profiles.TierPro, []string{"solar_pv"}, []string{"removed_group"}, []string{"loft_dormer"}, false},
		{"other group matches other tag", profiles.TierPro, nil, []string{"other"}, []string{"other"}, true},
		{"tag outside group still matches", profiles.TierPro, []string{"conservatory"}, []string{"renewables"}, []string{"conservatory"}, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			enq, notifs, queue := newEnqueuerHarness(t, tc.tier)
			app := testApplication(t, time.Date(2026, 6, 13, 8, 0, 0, 0, time.UTC))
			app.WorkTags = tc.appTags
			zone := testZoneAt(t, "zone-1", "auth0|alice", time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC))
			zone.WorkTags = tc.zoneTags
			zone.WorkTagGroups = tc.zoneGroups

			if err := enq.Enqueue(context.Background(), app, zone); err != nil {
				t.Fatalf("Enqueue: %v", err)
			}
			if got := len(notifs.created) == 1; got != tc.wantRecord {
				t.Errorf("record created = %v, want %v", got, tc.wantRecord)
			}
			if !tc.wantRecord && len(queue.queued) != 0 {
				t.Errorf("skipped application queued %d pushes", len(queue.queued))
			}
		})
	}
}

func TestEnqueuer_UntaggedSkipLogsAtInfoOnly(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		appTags  []string
		wantInfo bool
	}{
		{"untagged application logs", nil, true},
		{"tagged no-match does not log at info", []string{"rear_side_extension"}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var logs bytes.Buffer
			enq, _, _ := newEnqueuerHarness(t, profiles.TierPro)
			enq.logger = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelInfo}))
			app := testApplication(t, time.Date(2026, 6, 13, 8, 0, 0, 0, time.UTC))
			app.WorkTags = tc.appTags
			zone := testZoneAt(t, "zone-1", "auth0|alice", time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC))
			zone.WorkTags = []string{"solar_pv"}

			if err := enq.Enqueue(context.Background(), app, zone); err != nil {
				t.Fatalf("Enqueue: %v", err)
			}
			out := logs.String()
			if got := strings.Contains(out, "untagged application skipped by zone work filter"); got != tc.wantInfo {
				t.Errorf("info log present = %v, want %v; logs: %s", got, tc.wantInfo, out)
			}
			if tc.wantInfo && strings.Contains(out, "auth0|alice") {
				t.Errorf("log leaks user id: %s", out)
			}
		})
	}
}
