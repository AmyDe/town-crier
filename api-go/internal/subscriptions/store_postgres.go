package subscriptions

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// querier is the subset of *pgxpool.Pool (and pgx.Tx) the store uses.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// Store is the apple-notification idempotency store cmd/api's wiring accepts.
type Store interface {
	IsProcessed(ctx context.Context, notificationUUID string) (bool, error)
	MarkProcessed(ctx context.Context, notificationUUID string) error
}

var (
	_ Store            = (*PostgresNotificationStore)(nil)
	_ idempotencyStore = (*PostgresNotificationStore)(nil)
)

// PostgresNotificationStore records and detects processed App Store Server
// Notifications in the apple_notifications table. MarkProcessed is
// last-writer-wins, so a re-delivery that races past IsProcessed is absorbed.
type PostgresNotificationStore struct {
	db  querier
	now func() time.Time
}

// NewPostgresNotificationStore returns a store over the given pgx pool (or any
// querier). now supplies the processed_at timestamp for MarkProcessed.
func NewPostgresNotificationStore(db querier, now func() time.Time) *PostgresNotificationStore {
	return &PostgresNotificationStore{db: db, now: now}
}

const isProcessedQuery = "SELECT EXISTS(SELECT 1 FROM apple_notifications WHERE notification_uuid = $1)"

// IsProcessed reports whether the notification UUID has already been handled.
func (s *PostgresNotificationStore) IsProcessed(ctx context.Context, notificationUUID string) (bool, error) {
	var processed bool
	if err := s.db.QueryRow(ctx, isProcessedQuery, notificationUUID).Scan(&processed); err != nil {
		return false, fmt.Errorf("check processed notification %q: %w", notificationUUID, err)
	}
	return processed, nil
}

const markProcessedQuery = `
INSERT INTO apple_notifications (notification_uuid, processed_at)
VALUES ($1, $2)
ON CONFLICT (notification_uuid) DO UPDATE SET processed_at = EXCLUDED.processed_at`

// MarkProcessed records the notification as handled, stamped with the injected
// clock.
func (s *PostgresNotificationStore) MarkProcessed(ctx context.Context, notificationUUID string) error {
	_, err := s.db.Exec(ctx, markProcessedQuery, notificationUUID, s.now())
	if err != nil {
		return fmt.Errorf("mark processed notification %q: %w", notificationUUID, err)
	}
	return nil
}
