package entitlements

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Note appends an audit event for the user without changing a grant or the
// users row. UserID is taken from userID. It returns OutcomeDuplicate,
// recording nothing, when the external event id is known, and ErrUserNotFound
// when there is no users row, so an erased account gains no rows.
func (s *Service) Note(ctx context.Context, userID string, e Event) (Outcome, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return "", fmt.Errorf("begin ledger tx: %w", err)
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // no-op after Commit

	if _, err := lockCache(ctx, tx, userID); err != nil {
		return "", err
	}
	e.UserID = userID
	if e.OccurredAt.IsZero() {
		e.OccurredAt = s.now()
	}
	err = s.store.AppendEvent(ctx, tx, e)
	if errors.Is(err, ErrDuplicateEvent) {
		return OutcomeDuplicate, nil
	}
	if err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", fmt.Errorf("commit ledger tx: %w", err)
	}
	return e.Outcome, nil
}

// Seen reports whether an event with the external id was recorded.
func (s *Service) Seen(ctx context.Context, source EventSource, externalEventID string) (bool, error) {
	return s.store.EventExists(ctx, s.db, source, externalEventID)
}

// Grants returns every grant of the user ordered by id.
func (s *Service) Grants(ctx context.Context, userID string) ([]Grant, error) {
	return s.store.ListByUser(ctx, s.db, userID)
}

// Events returns every event of the user ordered by when it occurred.
func (s *Service) Events(ctx context.Context, userID string) ([]Event, error) {
	return s.store.ListEventsByUser(ctx, s.db, userID)
}

// StripeDueForReconcile returns the live Stripe grants whose period ends within
// window or has ended.
func (s *Service) StripeDueForReconcile(ctx context.Context, window time.Duration) ([]Grant, error) {
	return s.store.StripeDueForReconcile(ctx, s.db, s.now(), window)
}

// GoogleDueForReconcile returns the Google Play grants to re-read: those whose
// period ends within window or has ended, and recent purchases.
func (s *Service) GoogleDueForReconcile(ctx context.Context, window time.Duration) ([]Grant, error) {
	return s.store.GoogleDueForReconcile(ctx, s.db, s.now(), window)
}

// GoogleOverlapCandidates returns the users whose Google Play purchase may
// overlap a purchase in another store.
func (s *Service) GoogleOverlapCandidates(ctx context.Context) ([]string, error) {
	return s.store.GoogleOverlapCandidates(ctx, s.db)
}

// StripeOverlapCandidates returns the users whose live Stripe subscription may
// overlap another purchase.
func (s *Service) StripeOverlapCandidates(ctx context.Context) ([]string, error) {
	return s.store.StripeOverlapCandidates(ctx, s.db)
}
