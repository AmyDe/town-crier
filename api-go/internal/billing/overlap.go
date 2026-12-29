package billing

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

const overlapTimeout = 5 * time.Second

// Why billing ended a Stripe subscription. The strings are stored in event
// detail and, prefixed, on the Stripe cancellation.
const (
	reasonOverlapApple  = "overlap_apple"
	reasonOverlapGoogle = "overlap_google"
	reasonLifetime      = "superseded_by_lifetime"
	cancelMarker        = "tc:"
)

const (
	eventOverlapRefund   = "overlap_refund"
	eventOverlapRevoke   = "overlap_revoke"
	eventOverlapSync     = "overlap_sync"
	eventOverlapFailed   = "overlap_failed"
	eventOverlapLifetime = "overlap_lifetime"
)

// covers reports whether g entitles its user for good or renews by itself, so
// that paying for anything else alongside it bills twice.
func covers(g entitlements.Grant, now time.Time) bool {
	renews := g.AutoRenew && (g.Source == entitlements.SourceApple || g.Source == entitlements.SourceStripe ||
		g.Source == entitlements.SourceGoogle)
	return g.GivesAccessAt(now) && (g.IsLifetime() || renews)
}

// AppleActivated settles any overlap after an Apple grant was written. It never
// fails its caller: failures are audited and left for Reconcile.
func (s *Service) AppleActivated(ctx context.Context, userID string) {
	// Bounded and detached: the App Store request must neither wait out a
	// Stripe outage nor abandon a cancel half way.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), overlapTimeout)
	defer cancel()
	if err := s.SettleOverlap(ctx, userID); err != nil {
		s.logger.ErrorContext(ctx, "settle subscription overlap", "error", err)
	}
}

// SettleOverlap ends the user's Stripe subscriptions, refunding the unused
// part, when a renewing or lifetime Apple or Google Play purchase or a Stripe
// lifetime covers them. A Stripe lifetime is never refunded. It is safe to
// repeat.
func (s *Service) SettleOverlap(ctx context.Context, userID string) error {
	grants, err := s.ledger.Grants(ctx, userID)
	if err != nil {
		return fmt.Errorf("list grants: %w", err)
	}
	now := s.now()
	var subscriptions []string
	var lifetimeID string
	apple, google := false, false
	for _, g := range grants {
		switch g.Source {
		case entitlements.SourceStripe:
			// Stripe keeps charging a lapsed grace grant, so status decides.
			if g.Status == entitlements.StatusActive || g.Status == entitlements.StatusGrace {
				subscriptions = append(subscriptions, g.ExternalID)
			}
		case entitlements.SourceStripeLifetime:
			if g.GivesAccessAt(now) {
				lifetimeID = g.ExternalID
			}
		case entitlements.SourceApple, entitlements.SourceAppleLifetime:
			apple = apple || covers(g, now)
		case entitlements.SourceGoogle, entitlements.SourceGoogleLifetime:
			google = google || covers(g, now)
		}
	}

	var reason string
	switch {
	case lifetimeID != "":
		reason = reasonLifetime
	case apple:
		reason = reasonOverlapApple
	case google:
		reason = reasonOverlapGoogle
	}
	if (apple || google) && lifetimeID != "" {
		if err := s.alertLifetimeOverlap(ctx, userID, lifetimeID); err != nil {
			return err
		}
	}
	if reason == "" || len(subscriptions) == 0 {
		return nil
	}
	profile, err := s.profile(ctx, userID)
	if err != nil || profile == nil {
		return err
	}
	var errs []error
	for _, id := range subscriptions {
		errs = append(errs, s.supersede(ctx, profile, id, reason))
	}
	err = errors.Join(errs...)
	if err != nil {
		s.overlapFailed(ctx, userID, reason)
	}
	return err
}

func (s *Service) alertLifetimeOverlap(ctx context.Context, userID, paymentIntentID string) error {
	outcome, err := s.ledger.Note(ctx, userID, entitlements.Event{
		Source:          entitlements.EventSourceOverlap,
		EventType:       eventOverlapLifetime,
		GrantExternalID: paymentIntentID,
		ExternalEventID: paymentIntentID + ":" + eventOverlapLifetime,
		Outcome:         entitlements.OutcomeApplied,
	})
	if errors.Is(err, entitlements.ErrUserNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("record lifetime overlap: %w", err)
	}
	if outcome != entitlements.OutcomeDuplicate {
		s.alert(ctx, subscriptionevents.AlertOverlapLifetime)
	}
	return nil
}

func (s *Service) overlapFailed(ctx context.Context, userID, reason string) {
	// The caller's deadline may be what failed.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), overlapTimeout)
	defer cancel()
	detail, err := json.Marshal(overlapDetail{Reason: reason})
	if err == nil {
		_, err = s.ledger.Note(ctx, userID, entitlements.Event{
			Source:    entitlements.EventSourceOverlap,
			EventType: eventOverlapFailed,
			Outcome:   entitlements.OutcomeRejected,
			Detail:    detail,
		})
	}
	if err != nil {
		s.logger.ErrorContext(ctx, "record overlap failure", "error", err)
	}
	s.alert(ctx, subscriptionevents.AlertOverlapFailed)
}

func ended(sub Subscription) bool {
	return sub.Status == "canceled" || sub.Status == "incomplete_expired"
}

// supersededReason reports why billing itself ended sub.
func supersededReason(sub Subscription) (string, bool) {
	switch sub.CancelComment {
	case cancelMarker + reasonOverlapApple:
		return reasonOverlapApple, ended(sub)
	case cancelMarker + reasonOverlapGoogle:
		return reasonOverlapGoogle, ended(sub)
	case cancelMarker + reasonLifetime:
		return reasonLifetime, ended(sub)
	}
	return "", false
}

// supersede cancels the subscription and finishes the refund. The grant stays
// live until the refund is made, so Reconcile finds an unfinished one.
func (s *Service) supersede(ctx context.Context, profile *profiles.UserProfile, subscriptionID, reason string) error {
	sub, err := s.stripe.Subscription(ctx, subscriptionID)
	if errors.Is(err, ErrMissing) {
		return s.finishSupersede(ctx, profile, Subscription{ID: subscriptionID}, reason)
	}
	if err != nil {
		return err
	}
	if !ended(sub) {
		if err := s.stripe.CancelWithComment(ctx, sub.ID, cancelMarker+reason); err != nil {
			return err
		}
		if sub, err = s.stripe.Subscription(ctx, subscriptionID); err != nil {
			return err
		}
	}
	marked, ours := supersededReason(sub)
	if !ours {
		// It ended some other way, so there is nothing of ours to refund.
		_, err := s.ApplySubscription(ctx, sub.ID, Origin{entitlements.EventSourceOverlap, eventOverlapSync})
		return err
	}
	return s.finishSupersede(ctx, profile, sub, marked)
}

type overlapDetail struct {
	Reason      string `json:"reason"`
	RefundPence int64  `json:"refundPence"`
}

// finishSupersede refunds, records and revokes an already cancelled
// subscription. A revoked grant means it is done.
func (s *Service) finishSupersede(ctx context.Context, profile *profiles.UserProfile, sub Subscription, reason string) error {
	grants, err := s.ledger.Grants(ctx, profile.UserID)
	if err != nil {
		return fmt.Errorf("list grants: %w", err)
	}
	for _, g := range grants {
		if g.Source == entitlements.SourceStripe && g.ExternalID == sub.ID && g.Status == entitlements.StatusRevoked {
			return nil
		}
	}
	pence, err := s.refundUnused(ctx, sub)
	if err != nil {
		return err
	}
	detail, err := json.Marshal(overlapDetail{reason, pence})
	if err != nil {
		return fmt.Errorf("encode overlap detail: %w", err)
	}
	_, err = s.ledger.Note(ctx, profile.UserID, entitlements.Event{
		Source:          entitlements.EventSourceOverlap,
		EventType:       eventOverlapRefund,
		GrantExternalID: sub.ID,
		ExternalEventID: sub.ID + ":" + eventOverlapRefund,
		Outcome:         entitlements.OutcomeApplied,
		Detail:          detail,
	})
	if errors.Is(err, entitlements.ErrUserNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("record overlap: %w", err)
	}
	// The revoke_reason column has no value for a lifetime purchase.
	stored := entitlements.RevokeRevoke
	switch reason {
	case reasonOverlapApple:
		stored = entitlements.RevokeOverlapApple
	case reasonOverlapGoogle:
		stored = entitlements.RevokeOverlapGoogle
	}
	_, err = s.revoke(ctx, profile, entitlements.Change{
		Source:     entitlements.SourceStripe,
		ExternalID: sub.ID,
		Mutate:     func(*entitlements.Grant) *entitlements.Grant { return nil },
		Event:      entitlements.Event{Source: entitlements.EventSourceOverlap, EventType: eventOverlapRevoke},
	}, stored, subscriptionevents.AlertOverlapCancelled)
	return err
}

// unusedPence is the share of the invoice's period left after endedAt, in whole
// pence, rounded down.
func unusedPence(inv Invoice, endedAt time.Time) int64 {
	period := int64(inv.PeriodEnd.Sub(inv.PeriodStart) / time.Second)
	if inv.AmountPaid <= 0 || period <= 0 || endedAt.IsZero() {
		return 0
	}
	remaining := min(max(int64(inv.PeriodEnd.Sub(endedAt)/time.Second), 0), period)
	return inv.AmountPaid * remaining / period
}

// refundUnused returns the unused part of the latest invoice. The amount comes
// from the cancellation time, so a retry computes the same one, and refunds
// already made count against it after Stripe forgets the idempotency key.
func (s *Service) refundUnused(ctx context.Context, sub Subscription) (int64, error) {
	if sub.LatestInvoiceID == "" {
		return 0, nil
	}
	inv, err := s.stripe.Invoice(ctx, sub.LatestInvoiceID)
	if err != nil {
		return 0, err
	}
	pence := unusedPence(inv, sub.EndedAt)
	if pence <= 0 {
		return 0, nil
	}
	payments, err := s.stripe.PaidPaymentIntents(ctx, sub.LatestInvoiceID)
	if err != nil || len(payments) == 0 {
		return 0, err
	}
	refunded, err := s.stripe.RefundedPence(ctx, payments[0])
	if err != nil {
		return 0, err
	}
	if owed := pence - refunded; owed > 0 {
		key := idempotencyKey("overlap-refund", payments[0], strconv.FormatInt(owed, 10))
		if err := s.stripe.Refund(ctx, payments[0], owed, key); err != nil {
			return 0, fmt.Errorf("refund unused period: %w", err)
		}
	}
	return pence, nil
}
