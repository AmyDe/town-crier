package tagging

import (
	"context"
	"log/slog"
	"math"
	"slices"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
)

const (
	batchSize = 25
	// maxConsecutiveErrors batch errors in a row stop all further requests for
	// the run, so a hanging endpoint cannot use up the poll run's time.
	maxConsecutiveErrors = 2
	tracerName           = "github.com/AmyDe/town-crier/api-go/internal/tagging"
)

type tagStore interface {
	UntaggedByKeys(ctx context.Context, keys []applications.AppKey, version int) ([]applications.TagCandidate, error)
	UntaggedRecent(ctx context.Context, since time.Time, limit, version int) ([]applications.TagCandidate, error)
	SaveTags(ctx context.Context, results []applications.TagResult) error
	RecordTagFailure(ctx context.Context, keys []applications.AppKey) error
}

type classifier interface {
	Classify(ctx context.Context, batch Batch) (Response, error)
}

// TaggerConfig holds the tagger's limits. MaxRequests caps the model requests
// of the whole run; BackfillDays is how far back Backfill looks.
type TaggerConfig struct {
	Deployment   string
	MaxRequests  int
	BackfillDays int
}

// Tagger tags planning applications with the types of work they describe. It
// is built for one poll run: its request cap and counts cover the life of the
// value, and it is not safe for concurrent use.
type Tagger struct {
	store  tagStore
	client classifier
	cfg    TaggerConfig
	now    func() time.Time
	logger *slog.Logger
	tracer trace.Tracer

	requests  int
	capLogged bool
	errStreak int
	tagged    int
	gated     int
	failed    int
}

// NewTagger wires a Tagger.
func NewTagger(store tagStore, client classifier, cfg TaggerConfig, now func() time.Time, logger *slog.Logger) *Tagger {
	return &Tagger{store: store, client: client, cfg: cfg, now: now, logger: logger, tracer: otel.Tracer(tracerName)}
}

// TagKeys tags the untagged applications among keys. It returns nothing:
// failures are logged and counted against the applications' attempts, so they
// never stop the caller.
func (t *Tagger) TagKeys(ctx context.Context, keys []applications.AppKey) {
	candidates, err := t.store.UntaggedByKeys(ctx, keys, CurrentVersion)
	if err != nil {
		t.logger.WarnContext(ctx, "tagging.batch_failed", slog.String("stage", "load"), slog.Any("error", err))
		return
	}
	t.tag(ctx, candidates)
}

// Backfill tags recent untagged applications with the requests the run has
// left, then logs the run totals.
func (t *Tagger) Backfill(ctx context.Context) {
	remaining := t.cfg.MaxRequests - t.requests
	if remaining <= 0 {
		t.logCapReached(ctx)
	} else {
		since := t.now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -t.cfg.BackfillDays)
		candidates, err := t.store.UntaggedRecent(ctx, since, remaining*batchSize, CurrentVersion)
		if err != nil {
			t.logger.WarnContext(ctx, "tagging.batch_failed", slog.String("stage", "load"), slog.Any("error", err))
		} else {
			t.tag(ctx, candidates)
		}
	}
	t.logger.InfoContext(ctx, "tagging.run",
		slog.Int("requests", t.requests), slog.Int("tagged", t.tagged),
		slog.Int("gated", t.gated), slog.Int("failed", t.failed))
}

type pendingItem struct {
	candidate applications.TagCandidate
	baseTags  []string
}

func (t *Tagger) tag(ctx context.Context, candidates []applications.TagCandidate) {
	var gated []applications.TagResult
	var pending []pendingItem
	for _, c := range candidates {
		tags, callLLM := Gate(c.AppType)
		if callLLM {
			pending = append(pending, pendingItem{candidate: c, baseTags: tags})
			continue
		}
		gated = append(gated, applications.TagResult{Key: c.Key, Tags: tags, Version: CurrentVersion})
	}
	if len(gated) > 0 && t.save(ctx, gated) {
		t.gated += len(gated)
	}
	for batch := range slices.Chunk(pending, batchSize) {
		if !t.allowRequest(ctx) || ctx.Err() != nil {
			return
		}
		t.classify(ctx, batch)
	}
}

func (t *Tagger) allowRequest(ctx context.Context) bool {
	if t.errStreak >= maxConsecutiveErrors {
		return false
	}
	if t.requests >= t.cfg.MaxRequests {
		t.logCapReached(ctx)
		return false
	}
	t.requests++
	return true
}

func (t *Tagger) logCapReached(ctx context.Context) {
	if t.capLogged {
		return
	}
	t.capLogged = true
	t.logger.WarnContext(ctx, "tagging.cap_reached", slog.Int("maxRequests", t.cfg.MaxRequests))
}

func (t *Tagger) classify(ctx context.Context, items []pendingItem) {
	descriptions := make([]string, len(items))
	for i, it := range items {
		descriptions[i] = it.candidate.Description
	}
	ctx, span := t.tracer.Start(ctx, "tagging.batch")
	resp, err := t.client.Classify(ctx, NewBatch(descriptions))
	outcome := "ok"
	if err != nil {
		outcome = "error"
	}
	span.SetAttributes(
		attribute.Int("tagging.batch_size", len(items)),
		attribute.String("tagging.deployment", t.cfg.Deployment),
		attribute.Int("tagging.input_tokens", resp.Usage.InputTokens),
		attribute.Int("tagging.output_tokens", resp.Usage.OutputTokens),
		attribute.Int("tagging.reasoning_tokens", resp.Usage.ReasoningTokens),
		attribute.String("tagging.outcome", outcome),
	)
	span.End()

	if err != nil {
		if ctx.Err() != nil {
			return
		}
		t.errStreak++
		t.logger.WarnContext(ctx, "tagging.batch_failed", slog.Int("size", len(items)), slog.Any("error", err))
		t.recordFailures(ctx, items)
		return
	}

	t.errStreak = 0
	var results []applications.TagResult
	var failedItems []pendingItem
	for i, it := range items {
		if i >= len(resp.Items) || !resp.Items[i].OK {
			failedItems = append(failedItems, it)
			continue
		}
		res := resp.Items[i]
		results = append(results, applications.TagResult{
			Key:       it.candidate.Key,
			Tags:      mergeTags(it.baseTags, res.Tags),
			Dwellings: min(res.Dwellings, math.MaxInt16),
			Version:   CurrentVersion,
		})
	}
	if len(results) > 0 && t.save(ctx, results) {
		t.tagged += len(results)
	}
	t.recordFailures(ctx, failedItems)
}

func (t *Tagger) save(ctx context.Context, results []applications.TagResult) bool {
	if err := t.store.SaveTags(ctx, results); err != nil {
		t.logger.WarnContext(ctx, "tagging.batch_failed", slog.String("stage", "save"), slog.Any("error", err))
		return false
	}
	return true
}

func (t *Tagger) recordFailures(ctx context.Context, items []pendingItem) {
	if len(items) == 0 {
		return
	}
	keys := make([]applications.AppKey, len(items))
	for i, it := range items {
		keys[i] = it.candidate.Key
	}
	t.failed += len(items)
	if err := t.store.RecordTagFailure(ctx, keys); err != nil {
		t.logger.WarnContext(ctx, "tagging.batch_failed", slog.String("stage", "record_failure"), slog.Any("error", err))
	}
}

func mergeTags(base, llm []string) []string {
	merged := slices.Clone(base)
	for _, tag := range llm {
		if !slices.Contains(merged, tag) {
			merged = append(merged, tag)
		}
	}
	return merged
}
