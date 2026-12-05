package polling

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/AmyDe/town-crier/api-go/internal/planit"
	"github.com/AmyDe/town-crier/api-go/internal/webhooks"
)

const (
	runLeaseTTL = 65 * time.Minute
	// A stop signal leaves the container about 30 s before it is killed, so the
	// work after a cancelled run is bounded to fit inside that grace period.
	cancelledFlushTimeout = 10 * time.Second
	// The 55-minute run budget plus endOfRunTimeout and webhookDrainTimeout must
	// stay under the 3600 s replica timeout, leaving headroom for health and
	// lease release. The tagging backfill is optional, so it is cut off at
	// taggingEndOfRunDeadline after the run starts instead of adding to that sum.
	endOfRunTimeout         = 2 * time.Minute
	webhookDrainTimeout     = 2 * time.Minute
	taggingBackfillTimeout  = 5 * time.Minute
	taggingEndOfRunDeadline = 58 * time.Minute
	taggingMinBackfillTime  = 30 * time.Second
	leaseReleaseTimeout     = 5 * time.Second
	runSpanName             = "PlanIt poll run"
	tracerName              = "github.com/AmyDe/town-crier/api-go/internal/polling"
)

// OracleOutcome is what one oracle pass reports: Stop is set when a PlanIt
// limit ended the pass early, and the counts are the dev trial's per-night
// figures.
type OracleOutcome struct {
	Pages       int
	Stop        StopReason
	WideRecords int
	InBand      int
	NewDiffs    int
	Classified  map[string]int
}

type runLease interface {
	TryAcquire(ctx context.Context, ttl time.Duration) (LeaseAcquireResult, error)
	Release(ctx context.Context, handle LeaseHandle) LeaseReleaseOutcome
}

type runState interface {
	Load(ctx context.Context, from, to time.Time) ([]WindowState, error)
	LatestPageZeroAt(ctx context.Context, work planit.Work) (*time.Time, error)
}

type callCounter interface {
	CallsToday(ctx context.Context, now time.Time) (int, error)
}

type workReader interface {
	ReadWindow(ctx context.Context, w PlannedWork, state WindowState) WindowReadResult
	ReadDelta(ctx context.Context, w PlannedWork) WindowReadResult
}

type runCounters interface {
	Counts() RunCounts
}

type pushResetter interface{ Reset() }

type runFlusher interface {
	Flush(ctx context.Context) error
}

type runDispatcher interface {
	DispatchPending(ctx context.Context)
}

type webhookDrainer interface {
	Drain(ctx context.Context) webhooks.DrainResult
}

type taggingBackfiller interface {
	Backfill(ctx context.Context)
}

type healthSource interface {
	Inputs(ctx context.Context, now time.Time) (HealthInputs, error)
}

type pollSwitch interface {
	Enabled(ctx context.Context) (bool, error)
}

type oracleRunner interface {
	Run(ctx context.Context, now time.Time) (OracleOutcome, error)
}

// RunnerConfig holds the run-level settings: the planner limits, the run
// budget (POLLING_RUN_BUDGET_MINUTES) and whether the dev oracle runs.
type RunnerConfig struct {
	Plan          WindowPlanConfig
	RunBudget     time.Duration
	OracleEnabled bool
	// EndOfRunTimeout bounds the end-of-run dispatch and flush; zero means the
	// default of two minutes.
	EndOfRunTimeout time.Duration
	// WebhookDrainTimeout bounds the webhook drain that follows the flush; zero
	// means the default of two minutes.
	WebhookDrainTimeout time.Duration
	// TaggingBackfillTimeout bounds the tagging backfill that follows the
	// webhook drain; zero means the default of five minutes.
	TaggingBackfillTimeout time.Duration
	// TaggingEndOfRunDeadline is the time after the run starts by which the
	// tagging backfill must end; zero means 58 minutes. The backfill is skipped
	// when less than 30 seconds remain.
	TaggingEndOfRunDeadline time.Duration
}

// RunnerDeps are the collaborators of a Runner. Push, Webhooks, Tagging and
// Oracle may be nil.
type RunnerDeps struct {
	Switch   pollSwitch
	Lease    runLease
	State    runState
	Calls    callCounter
	Reader   workReader
	Counters runCounters
	Push     pushResetter
	Dispatch runDispatcher
	Flusher  runFlusher
	Webhooks webhookDrainer
	Tagging  taggingBackfiller
	Health   healthSource
	Oracle   oracleRunner
	Now      func() time.Time
	Log      *slog.Logger
}

// RunResult summarises one Runner.Run. Acquired is false when a peer held the
// lease and no work was done.
type RunResult struct {
	Acquired   bool
	Pages      int
	CallsToday int
	Stop       StopReason
	RetryAfter *time.Duration
	Health     Health
	Counts     RunCounts
}

// Runner is one hourly poll run.
type Runner struct {
	cfg RunnerConfig
	d   RunnerDeps
}

// NewRunner wires a Runner.
func NewRunner(cfg RunnerConfig, deps RunnerDeps) *Runner {
	return &Runner{cfg: cfg, d: deps}
}

// HasTagging reports whether the Runner has a tagging backfill step.
func (r *Runner) HasTagging() bool {
	return r.d.Tagging != nil
}

// Run takes the "polling" lease and, until the run budget is spent or the
// polling switch is off, plans and reads windows and deltas through the
// WindowReader. It then dispatches pending events, flushes pushes, drains
// webhooks, computes health (not for a switched-off run) and releases the
// lease. Dispatch runs even when no page was read, so events held over quiet
// hours go out at the first run after quiet hours end. A held lease returns
// without work.
// Limits such as backoff, the daily cap, 429, 403 and timeouts end the run
// normally; only lease and state failures return an error. When ctx is
// cancelled the run stops with StopCancelled and no error: it flushes pushes
// already queued, leaves pending events and webhook deliveries for the next
// run, computes no health and releases the lease. A cancel that arrives during
// the webhook drain also cuts the drain short.
func (r *Runner) Run(ctx context.Context) (RunResult, error) {
	acq, err := r.d.Lease.TryAcquire(ctx, runLeaseTTL)
	if err != nil {
		return RunResult{}, fmt.Errorf("acquire polling lease: %w", err)
	}
	if acq.TransientErr != nil {
		return RunResult{}, fmt.Errorf("acquire polling lease: %w", acq.TransientErr)
	}
	if !acq.Acquired {
		r.d.Log.InfoContext(ctx, "poll.lease_held")
		return RunResult{}, nil
	}
	defer r.releaseLease(ctx, acq.Handle)
	runStart := r.d.Now()

	ctx, span := otel.Tracer(tracerName).Start(ctx, runSpanName)
	defer span.End()

	res, err := r.loop(ctx)
	res.Acquired = true
	res.Counts = r.d.Counters.Counts()
	if err != nil {
		span.RecordError(err)
	}

	baseCtx := context.WithoutCancel(ctx)
	bound := r.cfg.EndOfRunTimeout
	if bound <= 0 {
		bound = endOfRunTimeout
	}
	cancelled := res.Stop == StopCancelled
	if cancelled {
		r.d.Log.InfoContext(baseCtx, "poll.cancelled", slog.Int("pages", res.Pages))
		bound = cancelledFlushTimeout
	}
	flushCtx, cancel := context.WithTimeout(baseCtx, bound)
	defer cancel()
	if !cancelled {
		r.d.Dispatch.DispatchPending(flushCtx)
	}
	if ferr := r.d.Flusher.Flush(flushCtx); ferr != nil {
		r.d.Log.WarnContext(baseCtx, "poll.flush_failed", slog.Any("error", ferr))
	}
	if errors.Is(flushCtx.Err(), context.DeadlineExceeded) && !cancelled {
		r.d.Log.WarnContext(baseCtx, "poll.end_of_run_timeout", slog.Duration("bound", bound))
	}
	if !cancelled && ctx.Err() == nil {
		r.drainWebhooks(ctx)
	}
	if !cancelled && ctx.Err() == nil {
		r.backfillTags(ctx, runStart)
	}
	if res.Stop != StopDisabled && !cancelled {
		res.Health = r.health(baseCtx, res.Counts)
	}
	r.setSpanAttrs(span, res)
	return res, err
}

// drainWebhooks has its own time limit so that a slow receiver cannot take time
// from the push flush. It stays cancellable so that a stop signal leaves time to
// release the lease before the container is killed.
func (r *Runner) drainWebhooks(ctx context.Context) {
	if r.d.Webhooks == nil {
		return
	}
	bound := r.cfg.WebhookDrainTimeout
	if bound <= 0 {
		bound = webhookDrainTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	r.d.Webhooks.Drain(ctx)
}

// backfillTags has its own time limit and stays cancellable, like drainWebhooks.
func (r *Runner) backfillTags(ctx context.Context, runStart time.Time) {
	if r.d.Tagging == nil {
		return
	}
	bound := r.cfg.TaggingBackfillTimeout
	if bound <= 0 {
		bound = taggingBackfillTimeout
	}
	deadline := r.cfg.TaggingEndOfRunDeadline
	if deadline <= 0 {
		deadline = taggingEndOfRunDeadline
	}
	left := runStart.Add(deadline).Sub(r.d.Now())
	if left < taggingMinBackfillTime {
		return
	}
	bound = min(bound, left)
	ctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	r.d.Tagging.Backfill(ctx)
}

func (r *Runner) loop(ctx context.Context) (RunResult, error) {
	var res RunResult
	if r.d.Push != nil {
		r.d.Push.Reset()
	}

	start := r.d.Now()
	budgetCtx, cancel := context.WithTimeout(ctx, r.cfg.RunBudget)
	defer cancel()

	skipped := map[WindowRef]struct{}{}
	oracleTried := false
	for {
		if ctx.Err() != nil {
			return cancelled(res), nil
		}
		now := r.d.Now()
		if now.Sub(start) >= r.cfg.RunBudget {
			res.Stop = StopRunBudget
			return res, r.finish(ctx, &res, now)
		}
		on, err := r.d.Switch.Enabled(ctx)
		if err != nil && ctx.Err() != nil {
			return cancelled(res), nil
		}
		if err != nil {
			res.Stop = StopError
			return res, fmt.Errorf("read polling switch: %w", err)
		}
		if !on {
			res.Stop = StopDisabled
			return res, r.finish(ctx, &res, now)
		}
		state, err := r.loadState(ctx, now, skipped)
		if err != nil && ctx.Err() != nil {
			return cancelled(res), nil
		}
		if err != nil {
			res.Stop = StopError
			return res, err
		}
		calls, err := r.d.Calls.CallsToday(ctx, now)
		if err != nil && ctx.Err() != nil {
			return cancelled(res), nil
		}
		if err != nil {
			res.Stop = StopError
			return res, fmt.Errorf("count calls today: %w", err)
		}
		res.CallsToday = calls

		if r.cfg.OracleEnabled && r.d.Oracle != nil && !oracleTried && alertBandComplete(state, now) {
			oracleTried = true
			out, oerr := r.d.Oracle.Run(budgetCtx, now)
			res.Pages += out.Pages
			if ctx.Err() != nil {
				return cancelled(res), nil
			}
			if oerr != nil {
				r.d.Log.WarnContext(ctx, "poll.oracle_failed", slog.Any("error", oerr))
			}
			if stop := budgetAware(out.Stop, ctx, budgetCtx); stop != "" {
				res.Stop = stop
				return res, r.finish(ctx, &res, r.d.Now())
			}
			continue
		}

		item := NextWindowWork(r.cfg.Plan, state, now, calls)
		if item == nil {
			res.Stop = StopNoWork
			return res, r.finish(ctx, &res, now)
		}

		var out WindowReadResult
		if item.DifferentStart != nil {
			out = r.d.Reader.ReadDelta(budgetCtx, *item)
		} else {
			out = r.d.Reader.ReadWindow(budgetCtx, *item, windowStateFor(state, item))
		}
		res.Pages += out.Pages
		if ctx.Err() != nil {
			return cancelled(res), nil
		}
		if stop := budgetAware(out.Stop, ctx, budgetCtx); stop != "" {
			if out.Err != nil && stop != StopRunBudget {
				r.d.Log.WarnContext(ctx, "poll.read_stopped", slog.String("work", string(item.Work)), slog.String("stop", string(stop)), slog.Any("error", out.Err))
			}
			res.Stop = stop
			var rl *planit.RateLimitError
			if errors.As(out.Err, &rl) {
				res.RetryAfter = rl.RetryAfter
			}
			return res, r.finish(ctx, &res, r.d.Now())
		}
		if item.DifferentStart == nil && !out.Complete {
			skipped[WindowRef{Axis: item.Axis, Day: item.Day}] = struct{}{}
		}
	}
}

func cancelled(res RunResult) RunResult {
	res.Stop = StopCancelled
	return res
}

func (r *Runner) releaseLease(ctx context.Context, h LeaseHandle) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), leaseReleaseTimeout)
	defer cancel()
	if out := r.d.Lease.Release(ctx, h); out != LeaseReleased {
		r.d.Log.WarnContext(ctx, "poll.lease_release_failed", slog.Int("outcome", int(out)))
	}
}

func (r *Runner) finish(ctx context.Context, res *RunResult, now time.Time) error {
	calls, err := r.d.Calls.CallsToday(context.WithoutCancel(ctx), now)
	if err != nil {
		return fmt.Errorf("count calls today: %w", err)
	}
	res.CallsToday = calls
	return nil
}

// budgetAware maps a read's stop reason, treating a timeout caused by the run
// budget's own deadline as run_budget.
func budgetAware(stop StopReason, parent, budget context.Context) StopReason {
	if stop == StopTimeout && budget.Err() != nil && parent.Err() == nil {
		return StopRunBudget
	}
	return stop
}

func (r *Runner) loadState(ctx context.Context, now time.Time, skipped map[WindowRef]struct{}) (WindowPlanState, error) {
	today := dateOnly(now.In(budgetLocation))
	windows, err := r.d.State.Load(ctx, today.AddDate(0, 0, -coverageBandMaxAge), today)
	if err != nil {
		return WindowPlanState{}, fmt.Errorf("load poll_window: %w", err)
	}
	for i := range windows {
		if _, ok := skipped[WindowRef{Axis: windows[i].Axis, Day: windows[i].Day}]; ok {
			at := now
			windows[i].LastCompleteAt = &at
		}
	}
	for ref := range skipped {
		if !hasWindow(windows, ref) {
			at := now
			windows = append(windows, WindowState{Axis: ref.Axis, Day: ref.Day, LastCompleteAt: &at})
		}
	}
	deltas := map[planit.Work]time.Time{}
	for _, work := range [...]planit.Work{planit.WorkDeltaStart, planit.WorkDeltaDecided} {
		at, err := r.d.State.LatestPageZeroAt(ctx, work)
		if err != nil {
			return WindowPlanState{}, fmt.Errorf("latest %s call: %w", work, err)
		}
		if at != nil {
			deltas[work] = *at
		}
	}
	return WindowPlanState{Windows: windows, DeltaStartedAt: deltas}, nil
}

func hasWindow(ws []WindowState, ref WindowRef) bool {
	return slices.ContainsFunc(ws, func(w WindowState) bool {
		return w.Axis == ref.Axis && w.Day.Equal(ref.Day)
	})
}

func windowStateFor(state WindowPlanState, item *PlannedWork) WindowState {
	i := slices.IndexFunc(state.Windows, func(w WindowState) bool {
		return w.Axis == item.Axis && w.Day.Equal(item.Day)
	})
	if i < 0 {
		return WindowState{Axis: item.Axis, Day: item.Day}
	}
	return state.Windows[i]
}

// alertBandComplete reports whether it is night and every alert-band window
// has completed since the night began.
func alertBandComplete(state WindowPlanState, now time.Time) bool {
	if isDay(now.In(budgetLocation)) {
		return false
	}
	return unverifiedWindows(state.Windows, now) == 0
}

func (r *Runner) health(ctx context.Context, counts RunCounts) Health {
	now := r.d.Now()
	in, err := r.d.Health.Inputs(ctx, now)
	if err != nil {
		r.d.Log.WarnContext(ctx, "poll.health_failed", slog.Any("error", err))
		return Health{}
	}
	today := dateOnly(now.In(budgetLocation))
	in.Windows, err = r.d.State.Load(ctx, today.AddDate(0, 0, -alertBandMaxAge), today)
	if err != nil {
		r.d.Log.WarnContext(ctx, "poll.health_failed", slog.Any("error", err))
		return Health{}
	}
	in.OracleEnabled = r.cfg.OracleEnabled
	in.SurgeThisRun = counts.Surge
	return ComputeHealth(in, now)
}

func (r *Runner) setSpanAttrs(span trace.Span, res RunResult) {
	span.SetAttributes(
		attribute.Int("poll.pages", res.Pages),
		attribute.Int("poll.calls_today", res.CallsToday),
		attribute.String("poll.stop_reason", string(res.Stop)),
		attribute.Bool("poll.enabled", res.Stop != StopDisabled),
		attribute.Int("poll.window_violations", res.Counts.Violations),
		attribute.Int("poll.window_missed", res.Counts.Missed),
	)
	if res.RetryAfter != nil {
		span.SetAttributes(attribute.Int64("poll.retry_after_seconds", int64(res.RetryAfter.Seconds())))
	}
	if res.Health.Level == "" {
		return
	}
	reasons := make([]string, len(res.Health.Reasons))
	for i, reason := range res.Health.Reasons {
		reasons[i] = string(reason)
	}
	// App Insights drops slice-valued span attributes, so the reasons are joined.
	facts := res.Health.Facts
	span.SetAttributes(
		attribute.String("poll.health", string(res.Health.Level)),
		attribute.String("poll.health_reasons", strings.Join(reasons, ",")),
		attribute.Int("poll.alert_band_unverified", facts.AlertBandUnverified),
		attribute.Int("poll.events.new_application_24h", facts.NewApplications24h),
		attribute.Int("poll.events.decision_24h", facts.Decisions24h),
		attribute.Int("poll.events.stale_24h", facts.StaleEvents24h),
		attribute.Int("poll.events.pending", facts.PendingEvents),
		attribute.Int64("poll.events.oldest_pending_minutes", int64(facts.OldestPending.Minutes())),
		attribute.Int("poll.notifications_24h", facts.Notifications24h),
		attribute.Int("poll.events.surge_24h", facts.Surges24h),
	)
}
