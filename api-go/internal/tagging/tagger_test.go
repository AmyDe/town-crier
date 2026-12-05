package tagging

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
)

type fakeTagStore struct {
	candidates map[applications.AppKey]applications.TagCandidate
	order      []applications.AppKey
	saved      map[applications.AppKey]applications.TagResult
	failures   map[applications.AppKey]int
	recentArgs []recentArgs
}

type recentArgs struct {
	since time.Time
	limit int
}

func newFakeTagStore(cs ...applications.TagCandidate) *fakeTagStore {
	s := &fakeTagStore{
		candidates: map[applications.AppKey]applications.TagCandidate{},
		saved:      map[applications.AppKey]applications.TagResult{},
		failures:   map[applications.AppKey]int{},
	}
	for _, c := range cs {
		s.candidates[c.Key] = c
		s.order = append(s.order, c.Key)
	}
	return s
}

func (s *fakeTagStore) untagged(k applications.AppKey) (applications.TagCandidate, bool) {
	c, ok := s.candidates[k]
	if !ok {
		return c, false
	}
	if _, done := s.saved[k]; done || s.failures[k] >= 3 {
		return c, false
	}
	return c, true
}

func (s *fakeTagStore) UntaggedByKeys(_ context.Context, keys []applications.AppKey, version int) ([]applications.TagCandidate, error) {
	var out []applications.TagCandidate
	for _, k := range keys {
		if c, ok := s.untagged(k); ok {
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *fakeTagStore) UntaggedRecent(_ context.Context, since time.Time, limit, version int) ([]applications.TagCandidate, error) {
	s.recentArgs = append(s.recentArgs, recentArgs{since, limit})
	var out []applications.TagCandidate
	for _, k := range s.order {
		if c, ok := s.untagged(k); ok && len(out) < limit {
			out = append(out, c)
		}
	}
	return out, nil
}

func (s *fakeTagStore) SaveTags(_ context.Context, rs []applications.TagResult) error {
	for _, r := range rs {
		s.saved[r.Key] = r
	}
	return nil
}

func (s *fakeTagStore) RecordTagFailure(_ context.Context, keys []applications.AppKey) error {
	for _, k := range keys {
		s.failures[k]++
	}
	return nil
}

type fakeClassifier struct {
	batches []Batch
	err     error
	errs    []error
	notOK   map[int]bool
	tags    []string
	usage   Usage
}

func (c *fakeClassifier) Classify(_ context.Context, b Batch) (Response, error) {
	c.batches = append(c.batches, b)
	if n := len(c.batches); n <= len(c.errs) && c.errs[n-1] != nil {
		return Response{}, c.errs[n-1]
	}
	if c.err != nil {
		return Response{}, c.err
	}
	items := make([]ItemResult, b.Len())
	for i := range items {
		if c.notOK[i+1] {
			continue
		}
		items[i] = ItemResult{OK: true, Tags: c.tags, Dwellings: 2}
	}
	return Response{Items: items, Usage: c.usage}, nil
}

func cand(i int, appType, desc string) applications.TagCandidate {
	return applications.TagCandidate{
		Key:         applications.AppKey{UID: fmt.Sprintf("uid-%d", i), AuthorityCode: "10"},
		Description: desc,
		AppType:     appType,
	}
}

func keysOf(cs ...applications.TagCandidate) []applications.AppKey {
	keys := make([]applications.AppKey, len(cs))
	for i, c := range cs {
		keys[i] = c.Key
	}
	return keys
}

type taggerHarness struct {
	tagger *Tagger
	store  *fakeTagStore
	client *fakeClassifier
	logs   *bytes.Buffer
	spans  *tracetest.SpanRecorder
}

func newHarness(t *testing.T, maxRequests int, cs ...applications.TagCandidate) taggerHarness {
	t.Helper()
	store := newFakeTagStore(cs...)
	client := &fakeClassifier{tags: []string{"solar_pv"}}
	var logs bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&logs, nil))
	rec := tracetest.NewSpanRecorder()
	tp := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec))
	t.Cleanup(func() { _ = tp.Shutdown(context.Background()) })
	tagger := NewTagger(store, client, TaggerConfig{
		Deployment:   "dep-1",
		MaxRequests:  maxRequests,
		BackfillDays: 90,
	}, func() time.Time { return time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC) }, logger)
	tagger.tracer = tp.Tracer("test")
	return taggerHarness{tagger, store, client, &logs, rec}
}

func TestTagger_TagKeys_GateRowsAreTaggedWithoutClientCall(t *testing.T) {
	t.Parallel()
	cs := []applications.TagCandidate{
		cand(1, "Trees", "fell an oak"), cand(2, "Conditions", "discharge"),
		cand(3, "Amendment", "minor"), cand(4, "Advertising", "sign"), cand(5, "Telecoms", "mast"),
	}
	h := newHarness(t, 40, cs...)

	h.tagger.TagKeys(context.Background(), keysOf(cs...))

	if len(h.client.batches) != 0 {
		t.Fatalf("client requests = %d, want 0", len(h.client.batches))
	}
	want := map[string]string{"uid-1": "trees", "uid-2": "conditions", "uid-3": "amendment", "uid-4": "advertising", "uid-5": "telecoms"}
	for _, r := range h.store.saved {
		if len(r.Tags) != 1 || r.Tags[0] != want[r.Key.UID] || r.Version != CurrentVersion {
			t.Errorf("%s saved %+v", r.Key.UID, r)
		}
	}
	if len(h.store.saved) != 5 {
		t.Errorf("saved %d, want 5", len(h.store.saved))
	}
}

func TestTagger_TagKeys_HeritageGetsListedBuildingPlusLLMTags(t *testing.T) {
	t.Parallel()
	c := cand(1, "Heritage", "replace roof tiles")
	h := newHarness(t, 40, c)
	h.client.tags = []string{"roof_works"}

	h.tagger.TagKeys(context.Background(), keysOf(c))

	if len(h.client.batches) != 1 {
		t.Fatalf("client requests = %d, want 1", len(h.client.batches))
	}
	got := h.store.saved[c.Key]
	if !slices.Equal(got.Tags, []string{"listed_building", "roof_works"}) || got.Dwellings != 2 {
		t.Errorf("saved %+v", got)
	}
}

func TestTagger_TagKeys_TagsOnce(t *testing.T) {
	t.Parallel()
	cs := []applications.TagCandidate{cand(1, "Full", "rear extension"), cand(2, "Full", "solar panels")}
	h := newHarness(t, 40, cs...)

	h.tagger.TagKeys(context.Background(), keysOf(cs...))
	h.tagger.TagKeys(context.Background(), keysOf(cs...))

	if len(h.client.batches) != 1 {
		t.Errorf("client requests = %d, want 1", len(h.client.batches))
	}
}

func TestTagger_TagKeys_AlreadyTaggedKeysMakeNoRequest(t *testing.T) {
	t.Parallel()
	c := cand(1, "Full", "rear extension")
	h := newHarness(t, 40, c)
	h.store.saved[c.Key] = applications.TagResult{Key: c.Key, Version: CurrentVersion}

	h.tagger.TagKeys(context.Background(), keysOf(c))

	if len(h.client.batches) != 0 {
		t.Errorf("client requests = %d, want 0", len(h.client.batches))
	}
}

func TestTagger_TagKeys_BatchesOf25RedactedDescriptions(t *testing.T) {
	t.Parallel()
	cs := make([]applications.TagCandidate, 26)
	for i := range cs {
		cs[i] = cand(i, "Full", "extension at 12 High Street")
	}
	h := newHarness(t, 40, cs...)

	h.tagger.TagKeys(context.Background(), keysOf(cs...))

	if len(h.client.batches) != 2 || h.client.batches[0].Len() != 25 || h.client.batches[1].Len() != 1 {
		t.Fatalf("batches = %d", len(h.client.batches))
	}
	if got := h.client.batches[0].items[0].Text; strings.Contains(got, "High Street") {
		t.Errorf("text not redacted: %q", got)
	}
}

func TestTagger_RequestCapIsSharedAndLoggedOnce(t *testing.T) {
	t.Parallel()
	cs := make([]applications.TagCandidate, 100)
	for i := range cs {
		cs[i] = cand(i, "Full", "rear extension")
	}
	h := newHarness(t, 2, cs...)

	h.tagger.TagKeys(context.Background(), keysOf(cs...))
	h.tagger.Backfill(context.Background())

	if len(h.client.batches) != 2 {
		t.Errorf("client requests = %d, want 2", len(h.client.batches))
	}
	if n := strings.Count(h.logs.String(), "tagging.cap_reached"); n != 1 {
		t.Errorf("tagging.cap_reached logged %d times, want 1", n)
	}
	if len(h.store.failures) != 0 {
		t.Errorf("capped items must not record failures: %v", h.store.failures)
	}
}

func TestTagger_ClientErrorRecordsFailureForEveryBatchItem(t *testing.T) {
	t.Parallel()
	cs := []applications.TagCandidate{cand(1, "Full", "a"), cand(2, "Full", "b"), cand(3, "Full", "c")}
	h := newHarness(t, 40, cs...)
	h.client.err = &StatusError{Code: 500}

	h.tagger.TagKeys(context.Background(), keysOf(cs...))

	for _, c := range cs {
		if h.store.failures[c.Key] != 1 {
			t.Errorf("%s failures = %d, want 1", c.Key.UID, h.store.failures[c.Key])
		}
	}
	if len(h.store.saved) != 0 {
		t.Errorf("saved %d, want 0", len(h.store.saved))
	}
	if !strings.Contains(h.logs.String(), "tagging.batch_failed") {
		t.Errorf("missing tagging.batch_failed log: %s", h.logs)
	}
}

func TestTagger_ItemNotOKRecordsFailureForThatItemOnly(t *testing.T) {
	t.Parallel()
	cs := []applications.TagCandidate{cand(1, "Full", "a"), cand(2, "Full", "b")}
	h := newHarness(t, 40, cs...)
	h.client.notOK = map[int]bool{2: true}

	h.tagger.TagKeys(context.Background(), keysOf(cs...))

	if h.store.failures[cs[1].Key] != 1 || h.store.failures[cs[0].Key] != 0 {
		t.Errorf("failures = %v", h.store.failures)
	}
	if _, ok := h.store.saved[cs[0].Key]; !ok {
		t.Error("item 1 not saved")
	}
}

func TestTagger_BatchSpanAndRunLog(t *testing.T) {
	t.Parallel()
	cs := []applications.TagCandidate{cand(1, "Full", "a"), cand(2, "Trees", "b")}
	h := newHarness(t, 40, cs...)
	h.client.usage = Usage{InputTokens: 100, OutputTokens: 50, ReasoningTokens: 20}

	h.tagger.Backfill(context.Background())

	spans := h.spans.Ended()
	if len(spans) != 1 || spans[0].Name() != "tagging.batch" {
		t.Fatalf("spans = %v", spans)
	}
	got := map[string]attribute.Value{}
	for _, a := range spans[0].Attributes() {
		got[string(a.Key)] = a.Value
	}
	want := map[string]any{
		"tagging.batch_size": int64(1), "tagging.deployment": "dep-1", "tagging.input_tokens": int64(100),
		"tagging.output_tokens": int64(50), "tagging.reasoning_tokens": int64(20), "tagging.outcome": "ok",
	}
	if len(got) != len(want) {
		t.Errorf("attributes = %v", got)
	}
	for k, v := range want {
		if got[k].AsInterface() != v {
			t.Errorf("%s = %v, want %v", k, got[k].AsInterface(), v)
		}
	}
	line := h.logs.String()
	for _, frag := range []string{"tagging.run", "requests=1", "tagged=1", "gated=1", "failed=0"} {
		if !strings.Contains(line, frag) {
			t.Errorf("run log missing %q: %s", frag, line)
		}
	}
}

func TestTagger_BatchSpanOutcomeError(t *testing.T) {
	t.Parallel()
	c := cand(1, "Full", "a")
	h := newHarness(t, 40, c)
	h.client.err = errors.New("boom")

	h.tagger.TagKeys(context.Background(), keysOf(c))

	spans := h.spans.Ended()
	if len(spans) != 1 {
		t.Fatalf("spans = %d", len(spans))
	}
	for _, a := range spans[0].Attributes() {
		if a.Key == "tagging.outcome" && a.Value.AsString() != "error" {
			t.Errorf("outcome = %v", a.Value)
		}
	}
}

func TestTagger_Backfill_LimitsToRemainingRequestsTimesBatchSizeWithinWindow(t *testing.T) {
	t.Parallel()
	c := cand(1, "Full", "a")
	h := newHarness(t, 4, c)

	h.tagger.Backfill(context.Background())

	if len(h.store.recentArgs) != 1 {
		t.Fatalf("UntaggedRecent calls = %d", len(h.store.recentArgs))
	}
	got := h.store.recentArgs[0]
	if got.limit != 100 || !got.since.Equal(time.Date(2026, 9, 6, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("args = %+v", got)
	}
}

func TestTagger_NeverLogsDescriptions(t *testing.T) {
	t.Parallel()
	c := cand(1, "Full", "secret description text")
	h := newHarness(t, 40, c)
	h.client.err = errors.New("boom")

	h.tagger.TagKeys(context.Background(), keysOf(c))
	h.tagger.Backfill(context.Background())

	if strings.Contains(h.logs.String(), "secret description") {
		t.Errorf("log leaked a description: %s", h.logs)
	}
}

func manyCandidates(n int) []applications.TagCandidate {
	cs := make([]applications.TagCandidate, n)
	for i := range cs {
		cs[i] = cand(i, "Full", "rear extension")
	}
	return cs
}

func TestTagger_TwoConsecutiveBatchErrorsStopFurtherRequests(t *testing.T) {
	t.Parallel()
	cs := manyCandidates(100)
	gate := cand(1000, "Trees", "fell an oak")
	h := newHarness(t, 40, append(cs, gate)...)
	h.client.err = errors.New("endpoint down")

	h.tagger.TagKeys(context.Background(), keysOf(cs...))
	h.tagger.TagKeys(context.Background(), keysOf(cs...))
	h.tagger.TagKeys(context.Background(), []applications.AppKey{gate.Key})
	h.tagger.Backfill(context.Background())

	if len(h.client.batches) != 2 {
		t.Errorf("client requests = %d, want 2", len(h.client.batches))
	}
	if _, ok := h.store.saved[gate.Key]; !ok {
		t.Error("gate row not tagged while the breaker is open")
	}
	if got := len(h.store.failures); got != 50 {
		t.Errorf("failures recorded for %d items, want only the 2 sent batches (50)", got)
	}
}

func TestTagger_SuccessResetsTheConsecutiveErrorCount(t *testing.T) {
	t.Parallel()
	cs := manyCandidates(100)
	h := newHarness(t, 40, cs...)
	boom := errors.New("boom")
	h.client.errs = []error{boom, nil, boom}

	h.tagger.TagKeys(context.Background(), keysOf(cs...))

	if len(h.client.batches) != 4 {
		t.Errorf("client requests = %d, want 4 (error, ok, error, ok)", len(h.client.batches))
	}
}

func TestTagger_CancelledContextDoesNotCountTowardTheBreaker(t *testing.T) {
	t.Parallel()
	cs := manyCandidates(100)
	h := newHarness(t, 40, cs...)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	h.client.err = context.Canceled

	h.tagger.TagKeys(ctx, keysOf(cs...))
	h.client.err = nil
	h.tagger.TagKeys(context.Background(), keysOf(cs...))

	if len(h.store.saved) != 100 {
		t.Errorf("saved %d, want 100", len(h.store.saved))
	}
}
