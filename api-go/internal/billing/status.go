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
