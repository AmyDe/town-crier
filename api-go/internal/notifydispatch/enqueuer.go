// Package notifydispatch is the poll-path notification fan-out for a new or
// decided planning application: the new-application zone fan-out (Enqueuer)
// and the non-decision to decision transition fan-out (DecisionDispatcher).
//
// It lives outside notifications to avoid an import cycle, because watchzones
// already imports notifications and the dispatchers depend on watchzones.
//
// Every dispatch is gated on a (userId, applicationUid, authorityId, eventType)
// dedup read, so a re-poll of an unchanged application never double-notifies.
// Free-tier users get the notification record (which feeds the weekly digest)
// but no instant push.
//
// Neither dispatcher sends a push itself: a push-eligible notification goes to
// a pushQueue (*PushCoalescer in production), which sends at most one push per
// (user, watch zone) plus one per-user "saved" bucket at cycle end. The
// dispatchers do the gating; the coalescer does none.
package notifydispatch

import (
	"context"
	"log/slog"
	"math"
	"slices"
	"sort"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/notifications"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/watchzones"
)

// notificationWriter is the consumer-side slice of the Notifications store the
// dispatchers need: a dedup read and a create.
type notificationWriter interface {
	GetByUserAndApplication(ctx context.Context, userID, applicationUID string, authorityID int, eventType notifications.EventType) (*notifications.DigestNotification, error)
	Create(ctx context.Context, n notifications.DigestNotification) error
}

// profileReader loads a user's profile to read the tier (instant push is
// paid-only) and the push preference.
type profileReader interface {
	Get(ctx context.Context, userID string) (*profiles.UserProfile, error)
}

// zoneRanker is the consumer-side slice of the watch-zone store the enqueuer
// needs: zoneMatcher's point-in-zone lookup plus GetByUserID, which the pause
// check uses to rank a user's zones oldest-first by (CreatedAt, ID)
// against their effective-tier watch-zone limit. *watchzones.PostgresStore
// (and the watchzones.Store interface cmd/worker wires) satisfy both.
type zoneRanker interface {
	zoneMatcher
	GetByUserID(ctx context.Context, userID string) ([]watchzones.WatchZone, error)
}

// pushQueue is the consumer-side contract the dispatchers hand an already
// push-eligible notification to, in place of sending inline. *PushCoalescer
// satisfies it. The coalescer does no gating of its own — a dispatcher must
// only ever call Add for a notification it has already determined is
// push-eligible (paid tier, push preference, per-source opt-in).
type pushQueue interface {
	Add(userID string, n notifications.DigestNotification)
}

// notificationMetricsRecorder is the consumer-side slice of the metrics registry
// the dispatchers record towncrier.notifications.created on, after a record is
// successfully persisted. *metrics.Registry satisfies it; nil leaves the counter
// dark (the default for the dispatch tests that don't assert on metrics).
type notificationMetricsRecorder interface {
	NotificationCreated(ctx context.Context, eventType, sources string)
}

// Enqueuer handles new-application zone fan-out: for a new application that
// matched a watch zone, it dedups, creates the notification record (which feeds
// the digest pipeline), and — for paid tiers with push enabled — queues an
// instant push for the poll cycle's coalescer to flush. The higher-level
// EnqueueForApplication runs the per-app zone fan-out the poll handler calls.
type Enqueuer struct {
	notifications notificationWriter
	zones         zoneRanker
	profiles      profileReader
	push          pushQueue
	newID         func() string
	now           func() time.Time
	logger        *slog.Logger
	metrics       notificationMetricsRecorder
	webhooks      webhookQueue
}

// WithWebhooks makes the enqueuer queue each record it creates for a Pro user
// for webhook delivery, and returns the enqueuer for chaining. Nil turns
// webhooks off.
func (e *Enqueuer) WithWebhooks(q webhookQueue) *Enqueuer {
	e.webhooks = q
	return e
}

// WithMetrics sets the recorder the enqueuer records
// towncrier.notifications.created on and returns the enqueuer for chaining.
func (e *Enqueuer) WithMetrics(rec notificationMetricsRecorder) *Enqueuer {
	e.metrics = rec
	return e
}

// NewEnqueuer wires the enqueuer. newID mints the notification id (a GUID in
// production); now stamps the record's creation time. Both are injected so tests
// can pin them.
func NewEnqueuer(
	notifs notificationWriter,
	zones zoneRanker,
	profs profileReader,
	push pushQueue,
	newID func() string,
	now func() time.Time,
	logger *slog.Logger,
) *Enqueuer {
	return &Enqueuer{
		notifications: notifs,
		zones:         zones,
		profiles:      profs,
		push:          push,
		newID:         newID,
		now:           now,
		logger:        logger,
	}
}

// EnqueueForApplication runs the new-application zone fan-out for one polled
// application: it finds every watch zone whose circle contains the application's
// coordinates (cross-partition) and enqueues a NewApplication notification for
// each zone created on or before detectedAt, the moment we first learned of the
// event. A zone created after that is skipped: its owner only subscribes to
// events from creation onward. An application without coordinates fans out to
// nothing.
func (e *Enqueuer) EnqueueForApplication(ctx context.Context, app applications.PlanningApplication, detectedAt time.Time) error {
	if app.Latitude == nil || app.Longitude == nil {
		return nil
	}
	zones, err := e.zones.FindZonesContaining(ctx, *app.Latitude, *app.Longitude)
	if err != nil {
		return err
	}
	for _, zone := range zones {
		if zone.CreatedAt.After(detectedAt) {
			continue
		}
		if err := e.Enqueue(ctx, app, zone); err != nil {
			return err
		}
	}
	return nil
}

// Enqueue runs the per-(zone, application) fan-out for a NewApplication event.
// It is idempotent: a re-poll that finds an existing notification for
// (user, application, authority, NewApplication) is a no-op.
func (e *Enqueuer) Enqueue(ctx context.Context, app applications.PlanningApplication, zone watchzones.WatchZone) error {
	existing, err := e.notifications.GetByUserAndApplication(ctx, zone.UserID, app.UID, app.AreaID, notifications.EventNewApplication)
	if err != nil {
		return err
	}
	if existing != nil {
		return nil
	}

	profile, err := e.profiles.Get(ctx, zone.UserID)
	if err != nil {
		// A missing profile is not a fan-out failure — the user may have been
		// deleted between zone creation and this poll. Skip them.
		e.logger.WarnContext(ctx, "enqueue: profile unavailable, skipping", "user", zone.UserID, "error", err)
		return nil
	}
	if profile == nil {
		return nil
	}

	// After a downgrade, zones ranked beyond the tier's limit (oldest first by
	// (CreatedAt, ID)) stop generating records; watchzones.handler derives the
	// same "paused" field. The unlimited tier skips the ranking query.
	limit := profile.EffectiveTier(e.now()).WatchZoneLimit()
	if limit < math.MaxInt32 {
		userZones, zerr := e.zones.GetByUserID(ctx, zone.UserID)
		if zerr != nil {
			return zerr
		}
		if len(userZones) > limit && isPaused(userZones, zone.ID, limit) {
			e.logger.DebugContext(ctx, "enqueue: zone paused (over quota), skipping",
				"user", zone.UserID, "zone", zone.ID, "limit", limit)
			return nil
		}
	}

	if skipForWorkTags(zone, profile.EffectiveTier(e.now()), app) {
		e.logger.DebugContext(ctx, "enqueue: zone tag filter, skipping",
			"user", zone.UserID, "zone", zone.ID, "uid", app.UID)
		return nil
	}

	zoneID := zone.ID
	n := newRecord(recordInput{
		id:          e.newID(),
		userID:      zone.UserID,
		app:         app,
		watchZoneID: &zoneID,
		eventType:   notifications.EventNewApplication,
		sources:     sourceZone,
		now:         e.now().UTC(),
	})

	// Free tiers (including a lapsed paid tier) get the record for the weekly
	// digest but no push.
	queuePush := profile.EffectiveTier(e.now()).IsPaid() && profile.Preferences.PushEnabled
	n.PushSent = queuePush

	if err := e.notifications.Create(ctx, n); err != nil {
		return err
	}
	if queuePush {
		e.push.Add(zone.UserID, n)
	}
	queueWebhook(ctx, e.webhooks, e.logger, profile, e.now(), n, app, zone.Name)
	if e.metrics != nil {
		e.metrics.NotificationCreated(ctx, string(n.EventType), n.Sources)
	}
	return nil
}

// skipForWorkTags reports whether the zone's work tag filter excludes app. The
// filter applies only to Pro, and an untagged application (WorkTags nil) fails
// open because a missed lead cannot be recovered and an extra alert can.
func skipForWorkTags(zone watchzones.WatchZone, tier profiles.SubscriptionTier, app applications.PlanningApplication) bool {
	if !tier.IsPaidPro() || app.WorkTags == nil {
		return false
	}
	wanted := zone.EffectiveWorkTags()
	if len(wanted) == 0 {
		return false
	}
	return !slices.ContainsFunc(app.WorkTags, func(t string) bool { return slices.Contains(wanted, t) })
}

// isPaused reports whether the zone identified by zoneID is paused:
// ranked oldest-first by (CreatedAt, ID) among zones (the owning user's full
// zone set), its rank exceeds limit. The caller only invokes this once it has
// already confirmed the tier is not unlimited. A zoneID absent from zones
// (should not happen — the caller passes the user's own zone) fails open
// (unpaused) rather than blocking a fan-out on a lookup mismatch.
func isPaused(zones []watchzones.WatchZone, zoneID string, limit int) bool {
	sorted := make([]watchzones.WatchZone, len(zones))
	copy(sorted, zones)
	sort.Slice(sorted, func(i, j int) bool {
		if !sorted[i].CreatedAt.Equal(sorted[j].CreatedAt) {
			return sorted[i].CreatedAt.Before(sorted[j].CreatedAt)
		}
		return sorted[i].ID < sorted[j].ID
	})
	for i, z := range sorted {
		if z.ID == zoneID {
			return i >= limit
		}
	}
	return false
}
