package billing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
)

const (
	reconcileWindow    = 48 * time.Hour
	reconcileEventType = "reconcile"
)

// Reconcile applies Stripe's state to every Stripe grant that ends within 48
// hours or has ended, then settles pending overlaps. One failure does not stop
// the rest; err reports that some failed.
func (s *Service) Reconcile(ctx context.Context) (checked, failed int, err error) {
	due, err := s.ledger.StripeDueForReconcile(ctx, reconcileWindow)
	if err != nil {
		return 0, 0, fmt.Errorf("list due grants: %w", err)
	}
	for _, g := range due {
		if ctx.Err() != nil {
			return checked, failed, ctx.Err()
		}
		checked++
		if _, err := s.ApplySubscription(ctx, g.ExternalID, Origin{entitlements.EventSourceReconcile, reconcileEventType}); err != nil {
			failed++
			s.logger.ErrorContext(ctx, "reconcile stripe subscription", "error", err)
		}
	}
	users, err := s.ledger.StripeOverlapCandidates(ctx)
	if err != nil {
		return checked, failed, fmt.Errorf("list overlap candidates: %w", err)
	}
	for _, userID := range users {
		if ctx.Err() != nil {
			return checked, failed, ctx.Err()
		}
		checked++
		if err := s.SettleOverlap(ctx, userID); err != nil {
			failed++
			s.logger.ErrorContext(ctx, "reconcile subscription overlap", "error", err)
		}
	}
	if failed > 0 {
		return checked, failed, errors.New("billing: some subscriptions failed to reconcile")
	}
	return checked, 0, nil
}
