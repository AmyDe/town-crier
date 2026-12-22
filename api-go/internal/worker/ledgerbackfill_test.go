package worker

import (
	"context"
	"errors"
	"log/slog"
	"testing"
)

type fakeBackfill struct {
	err   error
	calls int
}

func (f *fakeBackfill) Run(ctx context.Context) (int, int, error) {
	f.calls++
	if _, ok := ctx.Deadline(); !ok {
		return 0, 0, errors.New("no budget")
	}
	return 2, 3, f.err
}

func TestRun_SubscriptionLedgerBackfill(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		opts []Option
		want int
	}{
		"success":    {opts: []Option{WithLedgerBackfill(&fakeBackfill{})}, want: 0},
		"failure":    {opts: []Option{WithLedgerBackfill(&fakeBackfill{err: errors.New("boom")})}, want: 1},
		"nil runner": {want: 1},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			got := Run(context.Background(), "subscription-ledger-backfill", nil, nil, nil, nil, nil, nil, nil, nil,
				slog.New(slog.DiscardHandler), tc.opts...)
			if got != tc.want {
				t.Errorf("exit = %d, want %d", got, tc.want)
			}
		})
	}
}
