package billing

import (
	"context"
	"fmt"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
)

// Outcomes of the latest checkout, as sent to the web client.
const (
	outcomePending  = "pending"
	outcomeActive   = "active"
	outcomeRejected = "rejected_non_uk_card"
)

// pendingFor is how long an unfinished checkout reads as pending: the life of a
// Checkout Session.
const pendingFor = 24 * time.Hour

// scheduleTimeout bounds the call to Stripe that a status request makes.
const scheduleTimeout = 3 * time.Second

// scheduledChange returns the plan that the user's renewing web subscription
// moves to at the end of the paid period, and when. The plan is empty when no
// change is waiting. The ledger does not hold it, so this asks Stripe.
func (s *Service) scheduledChange(ctx context.Context, userID string) (planKey string, startsAt time.Time, err error) {
	grants, err := s.ledger.Grants(ctx, userID)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("list grants: %w", err)
	}
	for _, g := range grants {
		if g.Source != entitlements.SourceStripe || !g.AutoRenew || !g.GivesAccessAt(s.now()) {
			continue
		}
		ctx, cancel := context.WithTimeout(ctx, scheduleTimeout)
		defer cancel()
		next, err := s.stripe.ScheduledPrice(ctx, g.ExternalID)
		if err != nil {
			return "", time.Time{}, err
		}
		pl, _ := s.cfg.Prices.plan(next.PriceID)
		return pl.key, next.StartsAt, nil
	}
	return "", time.Time{}, nil
}

// trialAvailable reports whether a subscription checkout would start with the
// free trial.
func (s *Service) trialAvailable(ctx context.Context, userID string) (bool, error) {
	grants, err := s.ledger.Grants(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("list grants: %w", err)
	}
	return !hadTrial(grants), nil
}

// lastCheckoutOutcome describes only the checkout the user started last:
// "active" once that session's purchase is in the ledger,
// "rejected_non_uk_card" once it is refunded, "pending" for 24 hours while
// neither has happened, and "" otherwise or with no checkout.
func (s *Service) lastCheckoutOutcome(ctx context.Context, userID string) (string, error) {
	events, err := s.ledger.Events(ctx, userID)
	if err != nil {
		return "", fmt.Errorf("list events: %w", err)
	}
	var session string
	var started time.Time
	for _, e := range events {
		if e.Source == entitlements.EventSourceCheckout && e.EventType == checkoutCreated {
			session, started = e.GrantExternalID, e.OccurredAt
		}
	}
	if session == "" {
		return "", nil
	}
	for _, e := range events {
		if e.Source != entitlements.EventSourceCheckout || e.GrantExternalID != session {
			continue
		}
		switch e.EventType {
		case checkoutRejectedNonUK:
			return outcomeRejected, nil
		case checkoutCompleted:
			return outcomeActive, nil
		}
	}
	if s.now().Sub(started) < pendingFor {
		return outcomePending, nil
	}
	return "", nil
}
