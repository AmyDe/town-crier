package appevents

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"testing"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/tagging"
)

type fakeTagger struct {
	fan  *fakeFanOut
	keys [][]applications.AppKey
}

func (f *fakeTagger) TagKeys(_ context.Context, keys []applications.AppKey) {
	f.keys = append(f.keys, keys)
	f.fan.calls = append(f.fan.calls, "tag")
}

func TestDispatch_TagsBeforeFirstEnqueueWithLiveKeys(t *testing.T) {
	t.Parallel()
	now := at(12, 0)
	h := newHarness(now, DefaultConfig(),
		Event{ID: 1, UID: "a", AuthorityCode: "10", Kind: KindNewApplication, EventDate: date(6, 15), DetectedAt: now},
		Event{ID: 2, UID: "b", AuthorityCode: "11", Kind: KindDecision, EventDate: date(6, 15), DetectedAt: now},
		Event{ID: 3, UID: "old", AuthorityCode: "12", Kind: KindNewApplication, EventDate: date(1, 1), DetectedAt: now},
	)
	tg := &fakeTagger{fan: h.fan}
	h.d.WithTagger(tg)

	if _, err := h.d.Dispatch(context.Background()); err != nil {
		t.Fatal(err)
	}

	if len(h.fan.calls) == 0 || h.fan.calls[0] != "tag" {
		t.Errorf("calls = %v, want tag first", h.fan.calls)
	}
	want := []applications.AppKey{{UID: "a", AuthorityCode: "10"}, {UID: "b", AuthorityCode: "11"}}
	if len(tg.keys) != 1 || !slices.Equal(tg.keys[0], want) {
		t.Errorf("keys = %v, want %v", tg.keys, want)
	}
}

func TestDispatch_DoesNotTagInQuietHours(t *testing.T) {
	t.Parallel()
	now := at(23, 0)
	h := newHarness(now, DefaultConfig(),
		Event{ID: 1, UID: "a", Kind: KindNewApplication, EventDate: date(6, 15), DetectedAt: now})
	tg := &fakeTagger{fan: h.fan}
	h.d.WithTagger(tg)

	if _, err := h.d.Dispatch(context.Background()); err != nil {
		t.Fatal(err)
	}

	if len(tg.keys) != 0 {
		t.Errorf("tagger called in quiet hours: %v", tg.keys)
	}
}

func TestDispatch_DoesNotTagOnSurge(t *testing.T) {
	t.Parallel()
	now := at(12, 0)
	cfg := DefaultConfig()
	cfg.SurgeThreshold = 1
	h := newHarness(now, cfg,
		Event{ID: 1, UID: "a", Kind: KindNewApplication, EventDate: date(6, 15), DetectedAt: now},
		Event{ID: 2, UID: "b", Kind: KindNewApplication, EventDate: date(6, 15), DetectedAt: now},
	)
	tg := &fakeTagger{fan: h.fan}
	h.d.WithTagger(tg)

	res, err := h.d.Dispatch(context.Background())
	if err != nil || !res.Surge {
		t.Fatalf("res = %+v, err = %v", res, err)
	}

	if len(tg.keys) != 0 {
		t.Errorf("tagger called on surge: %v", tg.keys)
	}
}

type memTagStore struct {
	candidates map[applications.AppKey]applications.TagCandidate
	saved      map[applications.AppKey]bool
	failures   int
}

func (s *memTagStore) UntaggedByKeys(_ context.Context, keys []applications.AppKey, _ int) ([]applications.TagCandidate, error) {
	var out []applications.TagCandidate
	for _, k := range keys {
		if c, ok := s.candidates[k]; ok && !s.saved[k] {
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *memTagStore) UntaggedRecent(context.Context, time.Time, int, int) ([]applications.TagCandidate, error) {
	return nil, nil
}

func (s *memTagStore) SaveTags(_ context.Context, rs []applications.TagResult) error {
	for _, r := range rs {
		s.saved[r.Key] = true
	}
	return nil
}

func (s *memTagStore) RecordTagFailure(_ context.Context, keys []applications.AppKey) error {
	s.failures += len(keys)
	return nil
}

type countingClassifier struct {
	requests int
	err      error
}

func (c *countingClassifier) Classify(_ context.Context, b tagging.Batch) (tagging.Response, error) {
	c.requests++
	if c.err != nil {
		return tagging.Response{}, c.err
	}
	items := make([]tagging.ItemResult, b.Len())
	for i := range items {
		items[i] = tagging.ItemResult{OK: true, Tags: []string{"solar_pv"}}
	}
	return tagging.Response{Items: items}, nil
}

func realTaggerHarness(client *countingClassifier, events ...Event) (*harness, *memTagStore) {
	now := at(12, 0)
	h := newHarness(now, DefaultConfig(), events...)
	store := &memTagStore{candidates: map[applications.AppKey]applications.TagCandidate{}, saved: map[applications.AppKey]bool{}}
	for _, e := range events {
		k := applications.AppKey{UID: e.UID, AuthorityCode: e.AuthorityCode}
		store.candidates[k] = applications.TagCandidate{Key: k, Description: "extension", AppType: "Full"}
	}
	h.d.WithTagger(tagging.NewTagger(store, client, tagging.TaggerConfig{MaxRequests: 40, BackfillDays: 90},
		func() time.Time { return now }, slog.New(slog.DiscardHandler)))
	return h, store
}

func TestDispatch_TagsOnceAcrossDispatches(t *testing.T) {
	t.Parallel()
	now := at(12, 0)
	ev := Event{ID: 1, UID: "a", AuthorityCode: "10", Kind: KindNewApplication, EventDate: date(6, 15), DetectedAt: now}
	client := &countingClassifier{}
	h, store := realTaggerHarness(client, ev)
	h.store.events = append(h.store.events, Event{ID: 2, UID: "a", AuthorityCode: "10", Kind: KindDecision, EventDate: date(6, 15), DetectedAt: now})
	h.store.status[2] = StatusPending

	if _, err := h.d.Dispatch(context.Background()); err != nil {
		t.Fatal(err)
	}
	h.store.status[1], h.store.status[2] = StatusPending, StatusPending
	if _, err := h.d.Dispatch(context.Background()); err != nil {
		t.Fatal(err)
	}

	if client.requests != 1 || !store.saved[applications.AppKey{UID: "a", AuthorityCode: "10"}] {
		t.Errorf("requests = %d, saved = %v", client.requests, store.saved)
	}
}

func TestDispatch_DecisionEventForTaggedApplicationMakesNoRequest(t *testing.T) {
	t.Parallel()
	now := at(12, 0)
	ev := Event{ID: 1, UID: "a", AuthorityCode: "10", Kind: KindDecision, EventDate: date(6, 15), DetectedAt: now}
	client := &countingClassifier{}
	h, store := realTaggerHarness(client, ev)
	store.saved[applications.AppKey{UID: "a", AuthorityCode: "10"}] = true

	if _, err := h.d.Dispatch(context.Background()); err != nil {
		t.Fatal(err)
	}

	if client.requests != 0 {
		t.Errorf("requests = %d, want 0", client.requests)
	}
}

func TestDispatch_ClientErrorRecordsFailuresAndStillFansOutEveryEvent(t *testing.T) {
	t.Parallel()
	now := at(12, 0)
	var events []Event
	for i := 1; i <= 3; i++ {
		events = append(events, Event{ID: int64(i), UID: fmt.Sprintf("u%d", i), AuthorityCode: "10", Kind: KindNewApplication, EventDate: date(6, 15), DetectedAt: now})
	}
	client := &countingClassifier{err: errors.New("down")}
	h, store := realTaggerHarness(client, events...)

	res, err := h.d.Dispatch(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if res.Sent != 3 || len(h.fan.calls) != 3 {
		t.Errorf("sent = %d, calls = %v", res.Sent, h.fan.calls)
	}
	if store.failures != 3 {
		t.Errorf("failures = %d, want 3", store.failures)
	}
}

type ctxTagger struct {
	deadline time.Time
	ok       bool
	started  time.Time
}

func (f *ctxTagger) TagKeys(ctx context.Context, _ []applications.AppKey) {
	f.started = time.Now()
	f.deadline, f.ok = ctx.Deadline()
	<-ctx.Done()
}

func TestDispatch_SlowTaggerIsBoundedAndFanOutStillRuns(t *testing.T) {
	t.Parallel()
	now := at(12, 0)
	h := newHarness(now, DefaultConfig(),
		Event{ID: 1, UID: "a", Kind: KindNewApplication, EventDate: date(6, 15), DetectedAt: now},
		Event{ID: 2, UID: "b", Kind: KindNewApplication, EventDate: date(6, 15), DetectedAt: now},
	)
	tg := &ctxTagger{}
	h.d.WithTagger(tg)
	parentDeadline := time.Now().Add(400 * time.Millisecond)
	ctx, cancel := context.WithDeadline(context.Background(), parentDeadline)
	defer cancel()
	h.fan.onCall = func() {}

	if _, err := h.d.Dispatch(ctx); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(h.fan.calls, []string{"enqueue:a", "enqueue:b"}) {
		t.Errorf("calls = %v, want both events fanned out", h.fan.calls)
	}
	if !tg.ok {
		t.Fatal("TagKeys ctx has no deadline")
	}
	half := tg.started.Add(parentDeadline.Sub(tg.started) / 2)
	if tg.deadline.After(half.Add(5 * time.Millisecond)) {
		t.Errorf("tag deadline %v later than half of remaining %v", tg.deadline, half)
	}
}

func TestDispatch_TagDeadlineIsTagTimeoutWithoutParentDeadline(t *testing.T) {
	t.Parallel()
	now := at(12, 0)
	cfg := DefaultConfig()
	cfg.TagTimeout = 50 * time.Millisecond
	h := newHarness(now, cfg,
		Event{ID: 1, UID: "a", Kind: KindNewApplication, EventDate: date(6, 15), DetectedAt: now})
	tg := &ctxTagger{}
	h.d.WithTagger(tg)

	if _, err := h.d.Dispatch(context.Background()); err != nil {
		t.Fatal(err)
	}

	if !tg.ok {
		t.Fatal("TagKeys ctx has no deadline")
	}
	if got := tg.deadline.Sub(tg.started); got > cfg.TagTimeout+5*time.Millisecond || got <= 0 {
		t.Errorf("tag deadline after start = %v, want about %v", got, cfg.TagTimeout)
	}
}
