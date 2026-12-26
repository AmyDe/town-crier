package billing

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

const (
	eventCheckoutCompleted   = "checkout.session.completed"
	eventSubscriptionCreated = "customer.subscription.created"
	eventSubscriptionUpdated = "customer.subscription.updated"
	eventSubscriptionDeleted = "customer.subscription.deleted"
	eventDisputeCreated      = "charge.dispute.created"
	eventChargeRefunded      = "charge.refunded"
)

// Types of the checkout audit events that status reads. Each carries the
// Checkout Session id as its grant external id.
const (
	checkoutCreated       = "checkout_session_created"
	checkoutCompleted     = "checkout_completed"
	checkoutRejectedNonUK = "checkout_rejected_non_uk_card"
	countryGB             = "GB"
	modeSubscription      = "subscription"
	modePayment           = "payment"
	paymentStatusPaid     = "paid"
)

// handleEvent applies one verified webhook. The event id is recorded last, so
// a failure part way leaves Stripe's retry to run everything again; every step
// is safe to repeat.
func (s *Service) handleEvent(ctx context.Context, evt webhookEvent) error {
	seen, err := s.ledger.Seen(ctx, entitlements.EventSourceStripe, evt.ID)
	if err != nil {
		return fmt.Errorf("check event: %w", err)
	}
	if seen {
		return nil
	}

	var applied Applied
	switch evt.Type {
	case eventCheckoutCompleted:
		applied, err = s.completeCheckout(ctx, evt.ObjectID)
	case eventSubscriptionCreated, eventSubscriptionUpdated, eventSubscriptionDeleted:
		applied, err = s.ApplySubscription(ctx, evt.ObjectID, Origin{entitlements.EventSourceStripe, evt.Type})
	case eventDisputeCreated:
		applied, err = s.dispute(ctx, evt.ObjectID)
	case eventChargeRefunded:
		applied, err = s.refunded(ctx, evt.ObjectID)
	default:
		applied = Applied{Outcome: entitlements.OutcomeIgnored}
	}
	if err != nil {
		return err
	}

	record := entitlements.Event{
		Source:          entitlements.EventSourceStripe,
		ExternalEventID: evt.ID,
		EventType:       evt.Type,
		Outcome:         applied.Outcome,
	}
	if applied.UserID != "" {
		_, err = s.ledger.Note(ctx, applied.UserID, record)
		if !errors.Is(err, entitlements.ErrUserNotFound) {
			return wrap("record event", err)
		}
		record.Outcome = entitlements.OutcomeNoUser
	}
	_, err = s.ledger.Record(ctx, record)
	return wrap("record event", err)
}

func wrap(op string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	return nil
}

// completeCheckout applies a finished Checkout Session, first refusing a card
// that is not from the UK. A session with no card country is refused too.
func (s *Service) completeCheckout(ctx context.Context, sessionID string) (Applied, error) {
	fetchedAt := s.now()
	sess, err := s.stripe.CheckoutSession(ctx, sessionID)
	if errors.Is(err, ErrMissing) {
		s.alert(ctx, subscriptionevents.AlertRejected)
		return Applied{Outcome: entitlements.OutcomeRejected}, nil
	}
	if err != nil {
		return Applied{}, err
	}
	switch {
	case sess.Mode == modePayment && sess.Plan != PlanProLifetime:
		s.alert(ctx, subscriptionevents.AlertRejected)
		return Applied{Outcome: entitlements.OutcomeRejected}, nil
	case sess.Mode == modePayment && sess.PaymentStatus != paymentStatusPaid,
		sess.Mode != modePayment && sess.Mode != modeSubscription:
		return Applied{Outcome: entitlements.OutcomeIgnored}, nil
	}
	if sess.CardCountry != countryGB {
		return s.rejectNonUK(ctx, sess)
	}

	var applied Applied
	if sess.Mode == modePayment {
		applied, err = s.applyLifetime(ctx, sess, fetchedAt)
	} else {
		applied, err = s.ApplySubscription(ctx, sess.SubscriptionID, Origin{entitlements.EventSourceStripe, eventCheckoutCompleted})
	}
	if err != nil {
		return Applied{}, err
	}
	if applied.UserID != "" && (applied.Outcome == entitlements.OutcomeApplied || applied.Outcome == entitlements.OutcomeIgnoredStale) {
		if err := s.noteCheckout(ctx, applied.UserID, checkoutCompleted, sess.ID); err != nil {
			return Applied{}, err
		}
	}
	return applied, nil
}

func (s *Service) noteCheckout(ctx context.Context, userID, eventType, sessionID string) error {
	_, err := s.ledger.Note(ctx, userID, entitlements.Event{
		Source:          entitlements.EventSourceCheckout,
		EventType:       eventType,
		GrantExternalID: sessionID,
		ExternalEventID: sessionID + ":" + eventType,
		Outcome:         entitlements.OutcomeApplied,
	})
	if errors.Is(err, entitlements.ErrUserNotFound) {
		return nil
	}
	return wrap("record checkout", err)
}

// rejectNonUK returns the money, cancels any subscription and records the
// revoked grant. The refund comes first so that a retry still issues it.
func (s *Service) rejectNonUK(ctx context.Context, sess CheckoutSession) (Applied, error) {
	change := entitlements.Change{
		Event: entitlements.Event{Source: entitlements.EventSourceStripe, EventType: eventCheckoutCompleted},
	}
	userID := sess.UserID
	if sess.Mode == modePayment {
		if err := s.refundInFull(ctx, sess.PaymentIntentID); err != nil {
			return Applied{}, err
		}
		change.Source, change.ExternalID = entitlements.SourceStripeLifetime, sess.PaymentIntentID
		change.Mutate = lifetimeMutation(sess)
	} else {
		sub, err := s.stripe.Subscription(ctx, sess.SubscriptionID)
		if err != nil {
			return Applied{}, err
		}
		if err := s.refundInvoice(ctx, sub.LatestInvoiceID); err != nil {
			return Applied{}, err
		}
		if err := s.stripe.CancelSubscription(ctx, sub.ID); err != nil {
			return Applied{}, err
		}
		pl, ok := s.cfg.Prices.plan(sub.PriceID)
		if !ok {
			s.alert(ctx, subscriptionevents.AlertNonUKRefund)
			return Applied{Outcome: entitlements.OutcomeRejected}, nil
		}
		userID = sub.UserID
		change.Source, change.ExternalID = entitlements.SourceStripe, sub.ID
		change.Mutate = subscriptionMutation(sub, pl)
	}

	profile, err := s.profile(ctx, userID)
	if err != nil {
		return Applied{}, err
	}
	if profile == nil {
		s.alert(ctx, subscriptionevents.AlertNonUKRefund)
		return Applied{Outcome: entitlements.OutcomeNoUser}, nil
	}
	applied, err := s.revoke(ctx, profile, change, entitlements.RevokeNonUKCard, subscriptionevents.AlertNonUKRefund)
	if err != nil || applied.UserID == "" {
		return applied, err
	}
	return applied, s.noteCheckout(ctx, applied.UserID, checkoutRejectedNonUK, sess.ID)
}

func lifetimeMutation(sess CheckoutSession) func(*entitlements.Grant) *entitlements.Grant {
	return func(existing *entitlements.Grant) *entitlements.Grant {
		if existing != nil && existing.Status == entitlements.StatusRevoked {
			return nil
		}
		purchased := sess.Created
		return &entitlements.Grant{
			Tier:            entitlements.TierPro,
			ProductID:       PlanProLifetime,
			BillingInterval: entitlements.IntervalLifetime,
			Status:          entitlements.StatusActive,
			PurchasedAt:     &purchased,
		}
	}
}

// applyLifetime grants a paid lifetime purchase, keyed by its PaymentIntent. A
// second purchase by the same user is refunded.
func (s *Service) applyLifetime(ctx context.Context, sess CheckoutSession, fetchedAt time.Time) (Applied, error) {
	profile, err := s.profile(ctx, sess.UserID)
	if err != nil {
		return Applied{}, err
	}
	if profile == nil {
		s.alert(ctx, subscriptionevents.AlertNoUser)
		return Applied{Outcome: entitlements.OutcomeNoUser}, nil
	}
	change := entitlements.Change{
		Source:     entitlements.SourceStripeLifetime,
		ExternalID: sess.PaymentIntentID,
		EventAt:    fetchedAt,
		Mutate:     lifetimeMutation(sess),
		Event:      entitlements.Event{Source: entitlements.EventSourceStripe, EventType: eventCheckoutCompleted},
	}
	res, err := s.write(ctx, profile, changes(change))
	applied, err := s.applied(ctx, profile, res, err)
	if err != nil {
		return applied, err
	}
	if !boughtTwice(res.Grants, sess.PaymentIntentID) {
		// A failure here is audited and retried by Reconcile; the purchase stands.
		if err := s.SettleOverlap(ctx, profile.UserID); err != nil {
			s.logger.ErrorContext(ctx, "cancel subscription superseded by lifetime", "error", err)
		}
		return applied, nil
	}
	if err := s.refundInFull(ctx, sess.PaymentIntentID); err != nil {
		return Applied{}, err
	}
	return s.revoke(ctx, profile, change, entitlements.RevokeRefund, subscriptionevents.AlertDuplicatePurchase)
}

// boughtTwice reports whether the grant for paymentIntentID is active and an
// earlier recorded Stripe lifetime is too. Ledger ids follow commit order, so
// concurrent webhooks agree on which purchase to keep.
func boughtTwice(grants []entitlements.Grant, paymentIntentID string) bool {
	var this, first int64
	for _, g := range grants {
		if g.Source != entitlements.SourceStripeLifetime || g.Status != entitlements.StatusActive {
			continue
		}
		if g.ExternalID == paymentIntentID {
			this = g.ID
		}
		if first == 0 || g.ID < first {
			first = g.ID
		}
	}
	return this != 0 && this != first
}

// dispute cancels the customer's subscriptions, without refund since the
// dispute handles the money, and revokes every Stripe grant of the user.
func (s *Service) dispute(ctx context.Context, disputeID string) (Applied, error) {
	customerID, err := s.stripe.DisputeCustomer(ctx, disputeID)
	if errors.Is(err, ErrMissing) {
		s.alert(ctx, subscriptionevents.AlertRejected)
		return Applied{Outcome: entitlements.OutcomeRejected}, nil
	}
	if err != nil {
		return Applied{}, err
	}
	var userID string
	cancelled := map[string]bool{}
	if customerID != "" {
		subs, err := s.stripe.CustomerSubscriptions(ctx, customerID)
		if err != nil {
			return Applied{}, err
		}
		for _, sub := range subs {
			if sub.Status == "canceled" || sub.Status == "incomplete_expired" {
				continue
			}
			if err := s.stripe.CancelSubscription(ctx, sub.ID); err != nil {
				return Applied{}, err
			}
			cancelled[sub.ID] = true
		}
		userID, err = s.users.UserIDByStripeCustomerID(ctx, customerID)
		if err != nil && !errors.Is(err, profiles.ErrNotFound) {
			return Applied{}, fmt.Errorf("find disputing user: %w", err)
		}
	}
	profile, err := s.profile(ctx, userID)
	if err != nil {
		return Applied{}, err
	}
	if profile == nil {
		s.alert(ctx, subscriptionevents.AlertDispute)
		return Applied{Outcome: entitlements.OutcomeNoUser}, nil
	}

	res, err := s.write(ctx, profile, func(_ entitlements.Cache, grants []entitlements.Grant) ([]entitlements.Change, error) {
		var out []entitlements.Change
		for _, g := range grants {
			stripeGrant := g.Source == entitlements.SourceStripe || g.Source == entitlements.SourceStripeLifetime
			open := g.Status == entitlements.StatusActive || g.Status == entitlements.StatusGrace || cancelled[g.ExternalID]
			if !stripeGrant || !open {
				continue
			}
			at := s.now()
			if g.LastEventAt.After(at) {
				at = g.LastEventAt
			}
			out = append(out, entitlements.Change{
				Source:     g.Source,
				ExternalID: g.ExternalID,
				EventAt:    at,
				Mutate: func(existing *entitlements.Grant) *entitlements.Grant {
					revokeGrant(existing, entitlements.RevokeDispute)
					return existing
				},
				Event: entitlements.Event{Source: entitlements.EventSourceStripe, EventType: eventDisputeCreated},
			})
		}
		return out, nil
	})
	applied, err := s.applied(ctx, profile, res, err)
	if err == nil {
		s.alert(ctx, subscriptionevents.AlertDispute)
	}
	return applied, err
}

// refunded revokes the lifetime grant bought with a fully refunded charge. Our
// own refunds arrive here too, so a revoked grant keeps its reason.
func (s *Service) refunded(ctx context.Context, chargeID string) (Applied, error) {
	paymentIntentID, inFull, err := s.stripe.ChargeRefund(ctx, chargeID)
	if errors.Is(err, ErrMissing) {
		s.alert(ctx, subscriptionevents.AlertRejected)
		return Applied{Outcome: entitlements.OutcomeRejected}, nil
	}
	if err != nil {
		return Applied{}, err
	}
	ignored := Applied{Outcome: entitlements.OutcomeIgnored}
	if !inFull || paymentIntentID == "" {
		return ignored, nil
	}
	userID, err := s.ledger.Owner(ctx, paymentIntentID, entitlements.SourceStripeLifetime)
	if errors.Is(err, entitlements.ErrGrantNotFound) {
		return ignored, nil
	}
	if err != nil {
		return Applied{}, fmt.Errorf("find refunded purchase: %w", err)
	}
	profile, err := s.profile(ctx, userID)
	if err != nil || profile == nil {
		return ignored, err
	}
	// Writes even with nothing to revoke, so that a retry still syncs Auth0.
	res, err := s.write(ctx, profile, func(_ entitlements.Cache, grants []entitlements.Grant) ([]entitlements.Change, error) {
		for _, g := range grants {
			if g.Source != entitlements.SourceStripeLifetime || g.ExternalID != paymentIntentID || g.Status != entitlements.StatusActive {
				continue
			}
			at := s.now()
			if g.LastEventAt.After(at) {
				at = g.LastEventAt
			}
			return []entitlements.Change{{
				Source:     g.Source,
				ExternalID: g.ExternalID,
				EventAt:    at,
				Mutate: func(existing *entitlements.Grant) *entitlements.Grant {
					revokeGrant(existing, entitlements.RevokeRefund)
					return existing
				},
				Event: entitlements.Event{Source: entitlements.EventSourceStripe, EventType: eventChargeRefunded},
			}}, nil
		}
		return nil, nil
	})
	applied, err := s.applied(ctx, profile, res, err)
	if err == nil && len(res.Outcomes) == 0 {
		applied.Outcome = entitlements.OutcomeIgnored
	}
	return applied, err
}
