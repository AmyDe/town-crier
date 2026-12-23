package subscriptionsweep

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

type fakeRefresher struct {
	after entitlements.Cache
	err   error
}

func (f fakeRefresher) Refresh(context.Context, string) (entitlements.WriteResult, error) {
	return entitlements.WriteResult{Before: entitlements.Cache{Tier: entitlements.TierPro}, After: f.after}, f.err
}

func TestSweep_Primary(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		ledger fakeRefresher
		count  int
		synced string
		saved  bool
	}{
		"a lower grant takes over": {fakeRefresher{after: entitlements.Cache{Tier: entitlements.TierPersonal}}, 1, "Personal", false},
		"no grants":                {fakeRefresher{err: entitlements.ErrNoGrants}, 1, "Free", true},
		"ledger down":              {fakeRefresher{err: errors.New("down")}, 0, "", false},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			saver, auth0 := newFakeSaver(), newFakeAuth0()
			h := New(&fakeFinder{lapsed: []*profiles.UserProfile{lapsedProfile(t, "u1")}}, saver, auth0, nil,
				slog.New(slog.DiscardHandler), func() time.Time { return time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC) },
				WithLedger(tc.ledger))

			count, err := h.Run(context.Background())

			_, saved := saver.saved["u1"]
			if err != nil || count != tc.count || auth0.synced["u1"] != tc.synced || saved != tc.saved {
				t.Errorf("count = %d, synced = %q, saved = %v, err = %v", count, auth0.synced["u1"], saved, err)
			}
		})
	}
}
