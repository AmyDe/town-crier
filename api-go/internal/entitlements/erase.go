package entitlements

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Eraser deletes a user's ledger rows for account erasure.
type Eraser struct {
	db database
}

// NewEraser returns an Eraser over the pool.
func NewEraser(db database) *Eraser { return &Eraser{db: db} }

// DeleteAllByUserID deletes every grant and event of the user in one
// transaction. It is safe to repeat.
func (e *Eraser) DeleteAllByUserID(ctx context.Context, userID string) error {
	tx, err := e.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin ledger erasure: %w", err)
	}
	defer tx.Rollback(context.WithoutCancel(ctx)) //nolint:errcheck // no-op after Commit

	// Waits out an in-flight ledger write, whose uncommitted rows the deletes
	// below would otherwise miss.
	var locked int
	err = tx.QueryRow(ctx, `SELECT 1 FROM users WHERE user_id = $1 FOR UPDATE`, userID).Scan(&locked)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("lock user: %w", err)
	}
	for _, table := range []string{"subscription_grants", "subscription_events"} {
		if _, err := tx.Exec(ctx, `DELETE FROM `+table+` WHERE user_id = $1`, userID); err != nil {
			return fmt.Errorf("delete %s: %w", table, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit ledger erasure: %w", err)
	}
	return nil
}
