package entitlements

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// PostgresStore is the pgx-backed store of grants and events. It holds no
// connection; every call runs on the DBTX it is given.
type PostgresStore struct{}

// NewPostgresStore returns a PostgresStore.
func NewPostgresStore() *PostgresStore { return &PostgresStore{} }

const grantColumns = `id, user_id, source, external_id, tier, product_id, billing_interval, status,
	period_end, grace_until, auto_renew, in_trial, had_trial, purchased_at, revoke_reason,
	last_event_at, created_at, updated_at`

func scanGrant(row pgx.Row) (Grant, error) {
	var (
		g                            Grant
		source, tier, status         string
		productID, interval, revoked *string
	)
	err := row.Scan(&g.ID, &g.UserID, &source, &g.ExternalID, &tier, &productID, &interval, &status,
		&g.PeriodEnd, &g.GraceUntil, &g.AutoRenew, &g.InTrial, &g.HadTrial, &g.PurchasedAt, &revoked,
		&g.LastEventAt, &g.CreatedAt, &g.UpdatedAt)
	if err != nil {
		return Grant{}, err
	}
	g.Source, g.Tier, g.Status = Source(source), Tier(tier), Status(status)
	if productID != nil {
		g.ProductID = *productID
	}
	if interval != nil {
		g.BillingInterval = Interval(*interval)
	}
	if revoked != nil {
		g.RevokeReason = RevokeReason(*revoked)
	}
	return g, nil
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Upsert inserts the grant or updates the existing row for its (source,
// external_id), keeping created_at and never clearing had_trial. A row never
// changes user: when it belongs to someone else, nothing is written and
// ErrGrantOwnedByOther is returned without aborting an enclosing transaction.
// It sets
// created_at on insert and updated_at on every call from the database clock,
// ignoring g.CreatedAt and g.UpdatedAt, and returns the stored row.
func (*PostgresStore) Upsert(ctx context.Context, db DBTX, g Grant) (Grant, error) {
	row := db.QueryRow(ctx, `
INSERT INTO subscription_grants (user_id, source, external_id, tier, product_id, billing_interval, status,
	period_end, grace_until, auto_renew, in_trial, had_trial, purchased_at, revoke_reason,
	last_event_at, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, now(), now())
ON CONFLICT (source, external_id) DO UPDATE SET
	tier = EXCLUDED.tier,
	product_id = EXCLUDED.product_id,
	billing_interval = EXCLUDED.billing_interval,
	status = EXCLUDED.status,
	period_end = EXCLUDED.period_end,
	grace_until = EXCLUDED.grace_until,
	auto_renew = EXCLUDED.auto_renew,
	in_trial = EXCLUDED.in_trial,
	had_trial = subscription_grants.had_trial OR EXCLUDED.had_trial,
	purchased_at = COALESCE(EXCLUDED.purchased_at, subscription_grants.purchased_at),
	revoke_reason = EXCLUDED.revoke_reason,
	last_event_at = EXCLUDED.last_event_at,
	updated_at = EXCLUDED.updated_at
WHERE subscription_grants.user_id = EXCLUDED.user_id
RETURNING `+grantColumns,
		g.UserID, string(g.Source), g.ExternalID, string(g.Tier), nullable(g.ProductID),
		nullable(string(g.BillingInterval)), string(g.Status), g.PeriodEnd, g.GraceUntil,
		g.AutoRenew, g.InTrial, g.HadTrial, g.PurchasedAt, nullable(string(g.RevokeReason)),
		g.LastEventAt)
	out, err := scanGrant(row)
	if errors.Is(err, pgx.ErrNoRows) {
		return Grant{}, ErrGrantOwnedByOther
	}
	if err != nil {
		return Grant{}, fmt.Errorf("upsert grant: %w", err)
	}
	return out, nil
}

// ListByUser returns every grant of the user ordered by id.
func (*PostgresStore) ListByUser(ctx context.Context, db DBTX, userID string) ([]Grant, error) {
	rows, err := db.Query(ctx, `SELECT `+grantColumns+` FROM subscription_grants WHERE user_id = $1 ORDER BY id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list grants: %w", err)
	}
	return collectGrants(rows)
}

// ListEventsByUser returns every event of the user ordered by occurred_at, then
// id. Events recorded without a user are never returned.
func (*PostgresStore) ListEventsByUser(ctx context.Context, db DBTX, userID string) ([]Event, error) {
	rows, err := db.Query(ctx, `SELECT user_id, source, COALESCE(external_event_id, ''), event_type,
	COALESCE(grant_external_id, ''), outcome, detail, occurred_at
FROM subscription_events WHERE user_id = $1 ORDER BY occurred_at, id`, userID)
	if err != nil {
		return nil, fmt.Errorf("list events: %w", err)
	}
	events, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Event, error) {
		var (
			e               Event
			source, outcome string
		)
		err := row.Scan(&e.UserID, &source, &e.ExternalEventID, &e.EventType,
			&e.GrantExternalID, &outcome, &e.Detail, &e.OccurredAt)
		e.Source, e.Outcome = EventSource(source), Outcome(outcome)
		return e, err
	})
	if err != nil {
		return nil, fmt.Errorf("collect events: %w", err)
	}
	return events, nil
}

// FindBySourceExternalID returns the grant or ErrGrantNotFound.
func (*PostgresStore) FindBySourceExternalID(ctx context.Context, db DBTX, source Source, externalID string) (Grant, error) {
	g, err := scanGrant(db.QueryRow(ctx,
		`SELECT `+grantColumns+` FROM subscription_grants WHERE source = $1 AND external_id = $2`,
		string(source), externalID))
	if errors.Is(err, pgx.ErrNoRows) {
		return Grant{}, ErrGrantNotFound
	}
	if err != nil {
		return Grant{}, fmt.Errorf("find grant: %w", err)
	}
	return g, nil
}

// AppendEvent records the event, returning ErrDuplicateEvent when its
// (source, external event id) already exists. A duplicate does not abort an
// enclosing transaction.
func (*PostgresStore) AppendEvent(ctx context.Context, db DBTX, e Event) error {
	var detail any
	if len(e.Detail) > 0 {
		detail = e.Detail
	}
	tag, err := db.Exec(ctx, `
INSERT INTO subscription_events (user_id, source, external_event_id, event_type, grant_external_id, outcome, detail, occurred_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (source, external_event_id) WHERE external_event_id IS NOT NULL DO NOTHING`,
		nullable(e.UserID), string(e.Source), nullable(e.ExternalEventID), e.EventType,
		nullable(e.GrantExternalID), string(e.Outcome), detail, e.OccurredAt)
	if err != nil {
		return fmt.Errorf("append event: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDuplicateEvent
	}
	return nil
}

// EventExists reports whether an event with the external id was recorded.
func (*PostgresStore) EventExists(ctx context.Context, db DBTX, source EventSource, externalEventID string) (bool, error) {
	var exists bool
	err := db.QueryRow(ctx,
		`SELECT EXISTS (SELECT 1 FROM subscription_events WHERE source = $1 AND external_event_id = $2)`,
		string(source), externalEventID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("event exists: %w", err)
	}
	return exists, nil
}

// StripeDueForReconcile returns active or grace Stripe grants whose period_end
// is at or before now+window, including those already past it.
func (*PostgresStore) StripeDueForReconcile(ctx context.Context, db DBTX, now time.Time, window time.Duration) ([]Grant, error) {
	rows, err := db.Query(ctx, `SELECT `+grantColumns+` FROM subscription_grants
WHERE source = 'stripe' AND status IN ('active', 'grace') AND period_end <= $1
ORDER BY period_end, id`, now.Add(window))
	if err != nil {
		return nil, fmt.Errorf("stripe due for reconcile: %w", err)
	}
	return collectGrants(rows)
}

// googleAckWindow is how long after a Google Play purchase it stays due, so
// that a missed acknowledgement is retried before Google refunds it.
const googleAckWindow = 4 * 24 * time.Hour

// GoogleDueForReconcile returns, unless revoked or finished (expired with no
// auto-renew): google grants whose period_end is at or before now+window, and
// google and google_lifetime grants purchased in the last 4 days.
func (*PostgresStore) GoogleDueForReconcile(ctx context.Context, db DBTX, now time.Time, window time.Duration) ([]Grant, error) {
	rows, err := db.Query(ctx, `SELECT `+grantColumns+` FROM subscription_grants
WHERE (source = 'google' AND (status IN ('active', 'grace') OR auto_renew) AND status <> 'revoked' AND period_end <= $1)
	OR (source IN ('google', 'google_lifetime') AND (status IN ('active', 'grace') OR (status = 'expired' AND auto_renew))
		AND purchased_at >= $2)
ORDER BY period_end, id`, now.Add(window), now.Add(-googleAckWindow))
	if err != nil {
		return nil, fmt.Errorf("google due for reconcile: %w", err)
	}
	return collectGrants(rows)
}

// GoogleOverlapCandidates returns the users who may be paying twice: a live
// Google Play grant with a live Apple or Stripe one, or a live Google Play
// lifetime with another one or with their own Play subscription that still
// renews.
func (*PostgresStore) GoogleOverlapCandidates(ctx context.Context, db DBTX) ([]string, error) {
	rows, err := db.Query(ctx, `SELECT DISTINCT g.user_id FROM subscription_grants g
WHERE g.source IN ('google', 'google_lifetime') AND g.status IN ('active', 'grace') AND (EXISTS (
	SELECT 1 FROM subscription_grants o WHERE o.user_id = g.user_id
	AND o.source IN ('apple', 'apple_lifetime', 'stripe', 'stripe_lifetime') AND o.status IN ('active', 'grace'))
	OR (g.source = 'google_lifetime' AND EXISTS (
	SELECT 1 FROM subscription_grants o WHERE o.user_id = g.user_id AND o.id <> g.id
	AND ((o.source = 'google' AND o.auto_renew AND o.status <> 'revoked')
		OR (o.source = 'google_lifetime' AND o.status IN ('active', 'grace'))))))
ORDER BY g.user_id`)
	if err != nil {
		return nil, fmt.Errorf("google overlap candidates: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("collect google overlap candidates: %w", err)
	}
	return ids, nil
}

// StripeOverlapCandidates returns the users holding a live Stripe subscription
// grant together with a live Apple, Google Play or Stripe lifetime one.
func (*PostgresStore) StripeOverlapCandidates(ctx context.Context, db DBTX) ([]string, error) {
	rows, err := db.Query(ctx, `SELECT DISTINCT s.user_id FROM subscription_grants s
WHERE s.source = 'stripe' AND s.status IN ('active', 'grace') AND EXISTS (
	SELECT 1 FROM subscription_grants o WHERE o.user_id = s.user_id
	AND o.source IN ('apple', 'apple_lifetime', 'stripe_lifetime', 'google', 'google_lifetime')
	AND o.status IN ('active', 'grace'))
ORDER BY s.user_id`)
	if err != nil {
		return nil, fmt.Errorf("stripe overlap candidates: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("collect overlap candidates: %w", err)
	}
	return ids, nil
}

func collectGrants(rows pgx.Rows) ([]Grant, error) {
	defer rows.Close()
	var out []Grant
	for rows.Next() {
		g, err := scanGrant(rows)
		if err != nil {
			return nil, fmt.Errorf("scan grant: %w", err)
		}
		out = append(out, g)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate grants: %w", err)
	}
	return out, nil
}

// StoreGrantsByUsers returns the Stripe and Google Play grants of the given
// users that are active or in grace, ordered by id. Whether each still gives
// access at a given instant is for the caller to decide with GivesAccessAt.
func (*PostgresStore) StoreGrantsByUsers(ctx context.Context, db DBTX, userIDs []string) ([]Grant, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	rows, err := db.Query(ctx, `SELECT `+grantColumns+` FROM subscription_grants
WHERE source IN ('stripe', 'stripe_lifetime', 'google', 'google_lifetime') AND status IN ('active', 'grace')
	AND user_id = ANY($1)
ORDER BY id`, userIDs)
	if err != nil {
		return nil, fmt.Errorf("store grants by users: %w", err)
	}
	return collectGrants(rows)
}
