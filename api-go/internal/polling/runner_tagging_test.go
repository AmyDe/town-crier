package polling

import (
	"context"
	"slices"
	"testing"
	"time"
)

type fakeTaggingBackfill struct {
	w         *runWorld
	calls     int
	remaining time.Duration
}

func (f *fakeTaggingBackfill) Backfill(ctx context.Context) {
	f.calls++
	if deadline, ok := ctx.Deadline(); ok {
		f.remaining = time.Until(deadline)
	}
	f.w.events = append(f.w.events, "tag-backfill")
}

func rigWithBackfill(t *testing.T) (*runnerRig, *fakeTaggingBackfill) {
	t.Helper()
	r, _ := rigWithDrainer(t)
	backfill := &fakeTaggingBackfill{w: r.world}
	r.runner.d.Tagging = backfill
	return r, backfill
}

func TestRunner_RunsTaggingBackfillAfterWebhookDrain(t *testing.T) {
	t.Parallel()
	r, backfill := rigWithBackfill(t)

	if _, err := r.runner.Run(context.Background()); err != nil {
		t.Fatal(err)
	}

	want := []string{"reset", "dispatch", "flush", "drain", "tag-backfill"}
	if !slices.Equal(r.world.events, want) || backfill.calls != 1 {
		t.Fatalf("events = %v, want %v", r.world.events, want)
	}
}

func TestRunner_TaggingBackfillHasItsOwnTimeout(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name       string
		configured time.Duration
		want       time.Duration
	}{
		{"default of five minutes", 0, 5 * time.Minute},
		{"configured", 20 * time.Minute, 20 * time.Minute},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			r, backfill := rigWithBackfill(t)
			r.runner.cfg.TaggingBackfillTimeout = tc.configured

			if _, err := r.runner.Run(context.Background()); err != nil {
				t.Fatal(err)
			}

			if backfill.remaining > tc.want || backfill.remaining < tc.want-10*time.Second {
				t.Fatalf("backfill time limit = %v, want about %v", backfill.remaining, tc.want)
			}
		})
	}
}

func TestRunner_CancelledRunSkipsTaggingBackfill(t *testing.T) {
	t.Parallel()
	r, backfill := rigWithBackfill(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r.sw.onChecks = -1
	r.runner.d.Switch = cancelOnCheck{cancel: cancel, next: r.sw}

	res, err := r.runner.Run(ctx)

	if err != nil || res.Stop != StopCancelled || backfill.calls != 0 {
		t.Fatalf("stop = %s err = %v backfill = %d", res.Stop, err, backfill.calls)
	}
}

func TestRunner_CancelDuringFlushSkipsTaggingBackfill(t *testing.T) {
	t.Parallel()
	r, backfill := rigWithBackfill(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r.runner.d.Flusher = cancellingFlusher{r.flusher, cancel}

	if _, err := r.runner.Run(ctx); err != nil {
		t.Fatal(err)
	}

	if backfill.calls != 0 {
		t.Fatalf("backfill = %d, want 0 after a stop signal", backfill.calls)
	}
}
