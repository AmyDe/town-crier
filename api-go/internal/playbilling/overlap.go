package playbilling

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

const overlapTimeout = 5 * time.Second

const (
	eventStoreOverlap = "store_overlap"
	eventStopRenewal  = "overlap_stop_renewal"
)

func (s *Service) settleDetached(ctx context.Context, userID string) {
	// Bounded and detached: the request must neither wait out an outage nor
	// abandon a cancel half way.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), overlapTimeout)
	defer cancel()
	if err := s.SettleOverlaps(ctx, userID); err != nil {
		s.logger.ErrorContext(ctx, "settle play subscription overlap", "error", err)
	}
}

// SettleOverlaps deals with the user paying twice. Web billing cancels and
// refunds a covered web subscription, a Google Play lifetime stops renewal of
// the user's own Play subscription, and two store purchases that only a person
// can refund raise one owner alert. It is safe to repeat.
func (s *Service) SettleOverlaps(ctx context.Context, userID string) error {
	var errs []error
	if s.web != nil {
		if err := s.web.SettleOverlap(ctx, userID); err != nil {
			errs = append(errs, fmt.Errorf("settle web overlap: %w", err))
		}
	}
	grants, err := s.ledger.Grants(ctx, userID)
	if err != nil {
		return errors.Join(append(errs, fmt.Errorf("list grants: %w", err))...)
	}
	errs = append(errs, s.stopRenewalUnderLifetime(ctx, grants), s.alertStoreOverlap(ctx, userID, grants))
	return errors.Join(errs...)
}

func (s *Service) stopRenewalUnderLifetime(ctx context.Context, grants []entitlements.Grant) error {
	now := s.now()
	lifetime := false
	for _, g := range grants {
		lifetime = lifetime || (g.Source == entitlements.SourceGoogleLifetime && g.GivesAccessAt(now))
	}
	if !lifetime {
		return nil
	}
	var errs []error
	for _, g := range grants {
		// A held or paused subscription gives no access but would charge again.
		if g.Source != entitlements.SourceGoogle || !g.AutoRenew || g.Status == entitlements.StatusRevoked {
			continue
		}
		if err := s.stopRenewal(ctx, g); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// stopRenewal cancels and re-applies. A refused cancel is re-applied too, as the
// subscription can already be cancelled, and fails only if it still renews.
func (s *Service) stopRenewal(ctx context.Context, g entitlements.Grant) error {
	cancelErr := s.play.CancelSubscription(ctx, g.ExternalID, CancelStopRenewals)
	if cancelErr != nil && !errors.Is(cancelErr, ErrMissing) && !errors.Is(cancelErr, ErrRejected) {
		return cancelErr
	}
	// Not ApplySubscription, which would settle again.
	applied, err := s.applySubscription(ctx, g.ExternalID, Origin{Source: entitlements.EventSourceOverlap, EventType: eventStopRenewal}, "", false)
	if err != nil {
		return err
	}
	if applied.Rejection == RejectionMissing {
		return s.unknownAtGoogle(ctx, g)
	}
	if cancelErr == nil {
		return nil
	}
	current, ok, err := s.stored(ctx, g.UserID, g.ExternalID)
	if err != nil || !ok || !current.AutoRenew {
		return err
	}
	return fmt.Errorf("stop renewal: %w", cancelErr)
}

// alertStoreOverlap asks for a manual refund when a Google Play purchase is
// paid alongside an Apple one, or there are two lifetimes. Web billing raises
// its own alert for a Stripe lifetime, so those count only without it.
func (s *Service) alertStoreOverlap(ctx context.Context, userID string, grants []entitlements.Grant) error {
	now := s.now()
	var google *entitlements.Grant
	var apple, stripeLifetime, googleLifetime bool
	lifetimes := 0
	for _, g := range grants {
		covering := g.GivesAccessAt(now) && (g.IsLifetime() || g.AutoRenew)
		if !covering {
			continue
		}
		switch g.Source {
		case entitlements.SourceGoogle, entitlements.SourceGoogleLifetime:
			// The newest purchase keys the alert, so it is raised once.
			if google == nil || g.ID > google.ID {
				google = &g
			}
			googleLifetime = googleLifetime || g.IsLifetime()
		case entitlements.SourceApple, entitlements.SourceAppleLifetime:
			apple = true
		case entitlements.SourceStripeLifetime:
			if s.web != nil {
				continue
			}
			stripeLifetime = true
		default:
			continue
		}
		if g.IsLifetime() {
			lifetimes++
		}
	}
	needsRefund := apple || stripeLifetime || (googleLifetime && lifetimes > 1)
	if google == nil || !needsRefund {
		return nil
	}
	outcome, err := s.ledger.Note(ctx, userID, entitlements.Event{
		Source:          entitlements.EventSourceOverlap,
		EventType:       eventStoreOverlap,
		GrantExternalID: google.ExternalID,
		ExternalEventID: google.ExternalID + ":" + eventStoreOverlap,
		Outcome:         entitlements.OutcomeApplied,
	})
	if errors.Is(err, entitlements.ErrUserNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("record store overlap: %w", err)
	}
	if outcome != entitlements.OutcomeDuplicate {
		s.alert(ctx, subscriptionevents.AlertStoreOverlap)
	}
	return nil
}
