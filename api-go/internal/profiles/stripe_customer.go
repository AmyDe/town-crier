package profiles

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// SetStripeCustomerID stores customerID as the user's Stripe customer if the
// stored value is still previous (nil for none), and returns the value stored
// afterwards, so the first writer wins. It does not bump Version, because Save
// never writes this column. It returns ErrNotFound when there is no users row.
func (s *PostgresStore) SetStripeCustomerID(ctx context.Context, userID string, previous *string, customerID string) (string, error) {
	var stored *string
	err := s.db.QueryRow(ctx, `UPDATE users
SET stripe_customer_id = CASE WHEN stripe_customer_id IS NOT DISTINCT FROM $2 THEN $3 ELSE stripe_customer_id END
WHERE user_id = $1 RETURNING stripe_customer_id`, userID, previous, customerID).Scan(&stored)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("set stripe customer: %w", err)
	}
	if stored == nil {
		return "", errors.New("set stripe customer: stored value changed")
	}
	return *stored, nil
}

// UserIDByStripeCustomerID returns the user holding the Stripe customer, or
// ErrNotFound.
func (s *PostgresStore) UserIDByStripeCustomerID(ctx context.Context, customerID string) (string, error) {
	var userID string
	err := s.db.QueryRow(ctx, `SELECT user_id FROM users WHERE stripe_customer_id = $1`, customerID).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("find stripe customer owner: %w", err)
	}
	return userID, nil
}
