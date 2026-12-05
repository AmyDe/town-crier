// Package appevents drains the application_event outbox: it applies quiet
// hours, the age limit and the surge check, then fans each surviving event out
// to watch-zone notifications.
package appevents

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
)

// Event kinds and statuses match the application_event CHECK constraints.
const (
	KindNewApplication = "new_application"
	KindDecision       = "decision"

	StatusPending = "pending"
	StatusSent    = "sent"
	StatusStale   = "stale"
)

// Event is one pending outbox row.
type Event struct {
	ID            int64
	UID           string
	AuthorityCode string
	Kind          string
	EventDate     *time.Time
	DetectedAt    time.Time
}

// Config holds the dispatcher's tunables. QuietStart and QuietEnd are offsets
// from midnight Europe/London; the quiet window is [QuietStart, QuietEnd) and
// wraps midnight when QuietStart is later than QuietEnd.
type Config struct {
	QuietStart     time.Duration
	QuietEnd       time.Duration
	SurgeThreshold int
	MaxAgeDays     int
	// TagTimeout bounds in-Dispatch tagging (zero means 60s), capped at half the
	// time left on the caller's deadline so fan-out and the push flush keep the rest.
	TagTimeout time.Duration
}

// DefaultConfig returns quiet hours 22:00-07:00, a surge threshold of 10,000
// events per 24h and a 14-day age limit.
func DefaultConfig() Config {
	return Config{QuietStart: 22 * time.Hour, QuietEnd: 7 * time.Hour, SurgeThreshold: 10000, MaxAgeDays: 14}
}

// ParseTimeOfDay parses "HH:MM" into an offset from midnight.
func ParseTimeOfDay(s string) (time.Duration, error) {
	h, m, ok := strings.Cut(s, ":")
	hh, errH := strconv.Atoi(h)
	mm, errM := strconv.Atoi(m)
	if !ok || errH != nil || errM != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return 0, fmt.Errorf("invalid time of day %q, want HH:MM", s)
	}
	return time.Duration(hh)*time.Hour + time.Duration(mm)*time.Minute, nil
}

// Result reports what one Dispatch call did. Surge is true when the surge check
// tripped and every pending event was marked stale; the caller surfaces it as
// the appevents.surge health signal.
type Result struct {
	Quiet bool
	Surge bool
	Sent  int
	Stale int
	// Failed counts events whose fan-out failed in this call and stay pending.
	Failed int
}

// An event is abandoned as stale once it has failed at least MaxAttempts times
// and its first failure is at least MinFailureWindow old, so a short outage
// cannot exhaust the attempts of every pending event.
const (
	MaxAttempts      = 5
	MinFailureWindow = 2 * time.Hour
)

type eventStore interface {
	// Pending returns pending events, oldest detected_at first.
	Pending(ctx context.Context) ([]Event, error)
	MarkStale(ctx context.Context, ids []int64, at time.Time) error
	MarkSent(ctx context.Context, id int64, at time.Time) error
	// RecordFailure increments the event's attempt count, sets its first
	// failure time to at if unset, and returns both.
	RecordFailure(ctx context.Context, id int64, at time.Time) (int, time.Time, error)
	// CountActiveSince counts non-stale events detected at or after since.
	CountActiveSince(ctx context.Context, since time.Time) (int, error)
}

type applicationLoader interface {
	GetByUID(ctx context.Context, uid, authorityCode string) (applications.PlanningApplication, bool, error)
}

type decisionDispatcher interface {
	Dispatch(ctx context.Context, app applications.PlanningApplication) error
}

type enqueuer interface {
	EnqueueForApplication(ctx context.Context, app applications.PlanningApplication, detectedAt time.Time) error
}

type pushFlusher interface {
	Flush(ctx context.Context) error
}

type pushRecoverer interface {
	Recover(ctx context.Context, now time.Time) error
}

type tagger interface {
	TagKeys(ctx context.Context, keys []applications.AppKey)
}

// Dispatcher drains application_event. It holds no state between calls.
type Dispatcher struct {
	store    eventStore
	apps     applicationLoader
	decision decisionDispatcher
	enqueuer enqueuer
	push     pushFlusher
	recover  pushRecoverer
	tagger   tagger
	cfg      Config
	now      func() time.Time
	logger   *slog.Logger
	london   *time.Location
}

// NewDispatcher wires a Dispatcher.
func NewDispatcher(store eventStore, apps applicationLoader, decision decisionDispatcher, enq enqueuer, push pushFlusher, cfg Config, now func() time.Time, logger *slog.Logger) *Dispatcher {
	return &Dispatcher{store: store, apps: apps, decision: decision, enqueuer: enq, push: push, cfg: cfg, now: now, logger: logger, london: londonLocation()}
}

// WithRecovery makes Flush recover pending pushes before it sends. Without it,
// Flush only sends the pushes queued by Dispatch.
func (d *Dispatcher) WithRecovery(r pushRecoverer) *Dispatcher {
	d.recover = r
	return d
}

// WithTagger makes Dispatch tag the applications of its live events before it
// fans them out, so that tag filters see the tags. Tagging never fails Dispatch.
func (d *Dispatcher) WithTagger(t tagger) *Dispatcher {
	d.tagger = t
	return d
}

// Dispatch processes pending events once. Events stay pending during quiet
// hours. A failing event does not stop later events: it is logged, its attempt
// count is incremented and it is retried by the next call until it is
// abandoned (see MaxAttempts). Dispatch returns an error only when every
// attempted event failed, or when ctx is cancelled (which is not counted as an
// attempt).
func (d *Dispatcher) Dispatch(ctx context.Context) (Result, error) {
	now := d.now()
	local := now.In(d.london)
	if d.inQuietHours(local) {
		return Result{Quiet: true}, nil
	}

	pending, err := d.store.Pending(ctx)
	if err != nil {
		return Result{}, fmt.Errorf("load pending events: %w", err)
	}

	var res Result
	var staleIDs []int64
	var live []Event
	today := civilDay(local)
	for _, e := range pending {
		if today.Sub(d.effectiveDate(e)) > time.Duration(d.cfg.MaxAgeDays)*24*time.Hour {
			staleIDs = append(staleIDs, e.ID)
			continue
		}
		live = append(live, e)
	}
	if err := d.markStale(ctx, staleIDs, now); err != nil {
		return res, err
	}
	res.Stale = len(staleIDs)

	count, err := d.store.CountActiveSince(ctx, now.Add(-24*time.Hour))
	if err != nil {
		return res, fmt.Errorf("count recent events: %w", err)
	}
	if count > d.cfg.SurgeThreshold {
		ids := make([]int64, len(live))
		for i, e := range live {
			ids[i] = e.ID
		}
		if err := d.markStale(ctx, ids, now); err != nil {
			return res, err
		}
		res.Stale += len(ids)
		res.Surge = true
		d.logger.ErrorContext(ctx, "appevents surge: pending events marked stale", "appeventsSurge", true, "count", count, "threshold", d.cfg.SurgeThreshold)
		return res, nil
	}

	if d.tagger != nil && len(live) > 0 {
		d.tag(ctx, live)
	}

	attempted := 0
	var lastErr error
	for _, e := range live {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		attempted++
		sent, stale, err := d.process(ctx, e, now)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return res, ctxErr
			}
			lastErr = err
			if abandoned, ferr := d.recordFailure(ctx, e, err, now); ferr != nil {
				d.logger.ErrorContext(ctx, "appevents: record failure", "eventId", e.ID, "error", ferr)
				lastErr = ferr
			} else if abandoned {
				res.Stale++
			}
			res.Failed++
			continue
		}
		if sent {
			res.Sent++
		}
		if stale {
			res.Stale++
		}
	}
	if attempted > 0 && res.Failed == attempted {
		return res, fmt.Errorf("all %d attempted events failed: %w", attempted, lastErr)
	}
	return res, nil
}

const defaultTagTimeout = 60 * time.Second

func (d *Dispatcher) tag(ctx context.Context, live []Event) {
	bound := d.cfg.TagTimeout
	if bound <= 0 {
		bound = defaultTagTimeout
	}
	if dl, ok := ctx.Deadline(); ok {
		bound = min(bound, time.Until(dl)/2)
	}
	if bound <= 0 {
		return
	}
	tctx, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	d.tagger.TagKeys(tctx, keysOf(live))
}

func keysOf(events []Event) []applications.AppKey {
	keys := make([]applications.AppKey, len(events))
	for i, e := range events {
		keys[i] = applications.AppKey{UID: e.UID, AuthorityCode: e.AuthorityCode}
	}
	return keys
}

func (d *Dispatcher) process(ctx context.Context, e Event, now time.Time) (sent, stale bool, err error) {
	app, found, err := d.apps.GetByUID(ctx, e.UID, e.AuthorityCode)
	if err != nil {
		return false, false, fmt.Errorf("load application %q: %w", e.UID, err)
	}
	if !found {
		d.logger.ErrorContext(ctx, "appevents: application missing, marking event stale", "uid", e.UID, "authorityCode", e.AuthorityCode, "eventId", e.ID)
		if err := d.markStale(ctx, []int64{e.ID}, now); err != nil {
			return false, false, err
		}
		return false, true, nil
	}
	if err := d.fanOut(ctx, e, app); err != nil {
		return false, false, fmt.Errorf("fan out event %d: %w", e.ID, err)
	}
	if err := d.store.MarkSent(ctx, e.ID, d.now()); err != nil {
		return false, false, fmt.Errorf("mark event %d sent: %w", e.ID, err)
	}
	return true, false, nil
}

func (d *Dispatcher) recordFailure(ctx context.Context, e Event, cause error, now time.Time) (abandoned bool, err error) {
	attempts, firstFailedAt, err := d.store.RecordFailure(ctx, e.ID, now)
	if err != nil {
		return false, fmt.Errorf("record event %d failure: %w", e.ID, err)
	}
	d.logger.WarnContext(ctx, "appevents: event failed", "eventId", e.ID, "kind", e.Kind, "attempts", attempts, "error", cause)
	if attempts < MaxAttempts || now.Sub(firstFailedAt) < MinFailureWindow {
		return false, nil
	}
	if err := d.markStale(ctx, []int64{e.ID}, now); err != nil {
		return false, err
	}
	d.logger.ErrorContext(ctx, "appevents: event abandoned after max attempts", "eventId", e.ID, "kind", e.Kind, "attempts", attempts)
	return true, nil
}

// Flush sends the coalesced pushes queued by Dispatch: at most one per
// (user, zone) per run. When recovery is enabled and it is not quiet hours, it
// first queues pushes that earlier runs left pending. A recovery failure is
// logged and does not stop the flush.
func (d *Dispatcher) Flush(ctx context.Context) error {
	if d.recover != nil {
		now := d.now()
		if !d.inQuietHours(now.In(d.london)) {
			if err := d.recover.Recover(ctx, now); err != nil {
				d.logger.ErrorContext(ctx, "push.recovery_failed", "error", err)
			}
		}
	}
	return d.push.Flush(ctx)
}

func (d *Dispatcher) fanOut(ctx context.Context, e Event, app applications.PlanningApplication) error {
	if e.Kind == KindDecision {
		if err := d.decision.Dispatch(ctx, app); err != nil {
			return err
		}
	}
	return d.enqueuer.EnqueueForApplication(ctx, app, e.DetectedAt)
}

func (d *Dispatcher) markStale(ctx context.Context, ids []int64, at time.Time) error {
	if len(ids) == 0 {
		return nil
	}
	if err := d.store.MarkStale(ctx, ids, at); err != nil {
		return fmt.Errorf("mark events stale: %w", err)
	}
	return nil
}

func (d *Dispatcher) effectiveDate(e Event) time.Time {
	if e.EventDate != nil {
		return civilDay(*e.EventDate)
	}
	return civilDay(e.DetectedAt.In(d.london))
}

func (d *Dispatcher) inQuietHours(local time.Time) bool {
	offset := time.Duration(local.Hour())*time.Hour + time.Duration(local.Minute())*time.Minute + time.Duration(local.Second())*time.Second
	if d.cfg.QuietStart <= d.cfg.QuietEnd {
		return offset >= d.cfg.QuietStart && offset < d.cfg.QuietEnd
	}
	return offset >= d.cfg.QuietStart || offset < d.cfg.QuietEnd
}

// civilDay drops the time of day, keeping the calendar date in t's own zone, so
// day differences are exact multiples of 24h.
func civilDay(t time.Time) time.Time {
	y, m, day := t.Date()
	return time.Date(y, m, day, 0, 0, 0, 0, time.UTC)
}
