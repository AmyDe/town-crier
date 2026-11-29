package entitlements

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Sentinel errors returned by the store.
var (
	// ErrGrantNotFound means no grant matches the requested key.
	ErrGrantNotFound = errors.New("entitlements: grant not found")
	// ErrDuplicateEvent means an event with the same (source, external event
	// id) was already recorded.
	ErrDuplicateEvent = errors.New("entitlements: duplicate event")
)

// EventSource is the origin of an audit event.
type EventSource string

// EventSource values; the strings match the stored column values.
const (
	EventSourceApple     EventSource = "apple"
	EventSourceStripe    EventSource = "stripe"
	EventSourceOfferCode EventSource = "offer_code"
	EventSourceAdmin     EventSource = "admin"
	EventSourceReconcile EventSource = "reconcile"
	EventSourceCheckout  EventSource = "checkout"
	EventSourceOverlap   EventSource = "overlap"
	EventSourceErasure   EventSource = "erasure"
	EventSourceBackfill  EventSource = "backfill"
)

// Outcome is what happened to an event.
type Outcome string

// Outcome values; the strings match the stored column values.
const (
	OutcomeApplied        Outcome = "applied"
	OutcomeIgnoredStale   Outcome = "ignored_stale"
	OutcomeDuplicate      Outcome = "duplicate"
	OutcomeNoUser         Outcome = "no_user"
	OutcomeRejected       Outcome = "rejected"
	OutcomeShadowMismatch Outcome = "shadow_mismatch"
)

// Event is one append-only audit record. UserID, ExternalEventID and
// GrantExternalID are empty when not applicable. Detail is a JSON object and
// must not contain personal data.
type Event struct {
	UserID          string
	Source          EventSource
	ExternalEventID string
	EventType       string
	GrantExternalID string
	Outcome         Outcome
	Detail          []byte
	OccurredAt      time.Time
}

// DBTX is the pgx surface the store runs on; *pgxpool.Pool and pgx.Tx satisfy
// it, so callers choose whether a call joins a transaction.
type DBTX interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Store persists grants and events.
type Store interface {
	Upsert(ctx context.Context, db DBTX, g Grant) (Grant, error)
	ListByUser(ctx context.Context, db DBTX, userID string) ([]Grant, error)
	FindBySourceExternalID(ctx context.Context, db DBTX, source Source, externalID string) (Grant, error)
	AppendEvent(ctx context.Context, db DBTX, e Event) error
	EventExists(ctx context.Context, db DBTX, source EventSource, externalEventID string) (bool, error)
	StripeDueForReconcile(ctx context.Context, db DBTX, now time.Time, window time.Duration) ([]Grant, error)
}
