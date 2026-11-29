// Package subscriptionreminders persists which statutory subscription
// reminders have been claimed or sent, so each user is reminded once per
// billing period.
package subscriptionreminders

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Kind is the type of reminder, stored in subscription_reminders.kind.
type Kind string

const (
	// KindTrialEnding reminds a user that a free trial is about to convert to paid.
	KindTrialEnding Kind = "trial_ending"
	// KindAnnualRenewal reminds a user that an annual subscription is about to renew.
	KindAnnualRenewal Kind = "annual_renewal"
)

// Outcome is the recorded result of handling a claimed reminder.
type Outcome string

const (
	// OutcomeSent means at least one channel delivered the reminder.
	OutcomeSent Outcome = "sent"
	// OutcomeNoChannel means the user has neither an email nor a device token;
	// the claim is kept so the run does not retry.
	OutcomeNoChannel Outcome = "no_channel"
)

// ErrNotClaimed is returned by Record when no claim row exists for the key.
var ErrNotClaimed = errors.New("reminder not claimed")

// Claim identifies one reminder: a user, a kind and the end of the billing
// period it warns about. A changed PeriodEnd is a new claim.
type Claim struct {
	UserID    string
	Kind      Kind
	PeriodEnd time.Time
}

// Store is the claim-send-record contract the reminders handler consumes.
// Claim reports whether the caller won the claim (false when it already
// exists). Record stamps the channel, outcome and send time on a claimed row
// and errors when the claim does not exist. Release deletes the claim so a
// later run retries after a failed send.
type Store interface {
	Claim(ctx context.Context, c Claim) (bool, error)
	Record(ctx context.Context, c Claim, channel string, outcome Outcome, sentAt time.Time) error
	Release(ctx context.Context, c Claim) error
}

var _ Store = (*PostgresStore)(nil)

type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// PostgresStore is the subscription_reminders table. It stores no email address
// or other contact detail; rows cascade-delete with the user.
type PostgresStore struct {
	db querier
}

// NewPostgresStore returns a store over the given pgx pool (or any querier).
func NewPostgresStore(db querier) *PostgresStore {
	return &PostgresStore{db: db}
}

const claimQuery = `
INSERT INTO subscription_reminders (user_id, kind, period_end)
VALUES ($1, $2, $3)
ON CONFLICT (user_id, kind, period_end) DO NOTHING
RETURNING user_id`

// Claim inserts the claim row, returning true only for the caller that created
// it. A user that does not exist fails on the foreign key.
func (s *PostgresStore) Claim(ctx context.Context, c Claim) (bool, error) {
	var id string
	err := s.db.QueryRow(ctx, claimQuery, c.UserID, string(c.Kind), c.PeriodEnd).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("claim %s reminder for %q: %w", c.Kind, c.UserID, err)
	}
	return true, nil
}

const recordQuery = `
UPDATE subscription_reminders
SET channel = $4, outcome = $5, sent_at = $6
WHERE user_id = $1 AND kind = $2 AND period_end = $3`

// Record stores how a claimed reminder was handled. An empty channel is stored
// as NULL.
func (s *PostgresStore) Record(ctx context.Context, c Claim, channel string, outcome Outcome, sentAt time.Time) error {
	var ch *string
	if channel != "" {
		ch = &channel
	}
	tag, err := s.db.Exec(ctx, recordQuery, c.UserID, string(c.Kind), c.PeriodEnd, ch, string(outcome), sentAt)
	if err != nil {
		return fmt.Errorf("record %s reminder for %q: %w", c.Kind, c.UserID, err)
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("record %s reminder for %q: %w", c.Kind, c.UserID, ErrNotClaimed)
	}
	return nil
}

const releaseQuery = `
DELETE FROM subscription_reminders
WHERE user_id = $1 AND kind = $2 AND period_end = $3`

// Release deletes the claim. Releasing a claim that does not exist is not an error.
func (s *PostgresStore) Release(ctx context.Context, c Claim) error {
	if _, err := s.db.Exec(ctx, releaseQuery, c.UserID, string(c.Kind), c.PeriodEnd); err != nil {
		return fmt.Errorf("release %s reminder for %q: %w", c.Kind, c.UserID, err)
	}
	return nil
}
