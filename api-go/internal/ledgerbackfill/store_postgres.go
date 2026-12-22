package ledgerbackfill

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

// PostgresCandidates lists the users the backfill visits.
type PostgresCandidates struct {
	db querier
}

// NewPostgresCandidates returns a PostgresCandidates over the pool.
func NewPostgresCandidates(db querier) *PostgresCandidates { return &PostgresCandidates{db: db} }

// The last condition reaches users whose row has since become Free but who
// still hold a live grant from an earlier backfill.
const candidatesQuery = `
SELECT u.user_id FROM users u
WHERE u.tier <> 'Free' OR u.lifetime_tier <> 'Free' OR u.original_transaction_id IS NOT NULL
	OR EXISTS (SELECT 1 FROM subscription_grants g
		WHERE g.user_id = u.user_id AND g.status IN ('active', 'grace') AND g.last_event_at = $1)
ORDER BY u.user_id`

// Candidates returns every user with a paid or lifetime tier, an Apple original
// transaction id, or a live grant last written at backfilledAt.
func (s *PostgresCandidates) Candidates(ctx context.Context, backfilledAt time.Time) ([]string, error) {
	rows, err := s.db.Query(ctx, candidatesQuery, backfilledAt)
	if err != nil {
		return nil, fmt.Errorf("query backfill candidates: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("scan backfill candidates: %w", err)
	}
	return ids, nil
}
