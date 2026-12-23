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

// pastDueGrace is how long access lasts from the start of an unpaid period.
const pastDueGrace = 7 * 24 * time.Hour

const (
	statusTrialing   = "trialing"
	statusActive     = "active"
	statusPastDue    = "past_due"
	statusIncomplete = "incomplete"
)

// Origin names what caused a subscription to be applied, for the audit trail.
type Origin struct {
	Source    entitlements.EventSource
	EventType string
}

// Applied reports what applying Stripe's state did. UserID is empty when no
// user was found, and Outcome is then no_user, rejected or ignored.
type Applied struct {
	UserID  string
	Outcome entitlements.Outcome
}

// ApplySubscription fetches the subscription and writes its current state to
// the ledger. It cancels and refunds a second renewing subscription. It is safe
// to repeat; an error means the caller should retry.
func (s *Service) ApplySubscription(ctx context.Context, subscriptionID string, origin Origin) (Applied, error) {
	// Stamped before the fetch, so of two concurrent applies the one that saw
	// newer state wins.
	fetchedAt := s.now()
	sub, err := s.stripe.Subscription(ctx, subscriptionID)
	if errors.Is(err, ErrMissing) {
		s.alert(ctx, subscriptionevents.AlertRejected)
		return Applied{Outcome: entitlements.OutcomeRejected}, nil
	}
	if err != nil {
		return Applied{}, err
	}
	if sub.Status == statusIncomplete {
		return Applied{Outcome: entitlements.OutcomeIgnored}, nil
	}
	pl, ok := s.cfg.Prices.plan(sub.PriceID)
	if !ok || pl.lifetime() {
		s.alert(ctx, subscriptionevents.AlertRejected)
		return Applied{Outcome: entitlements.OutcomeRejected}, nil
	}
	profile, err := s.profile(ctx, sub.UserID)
	if err != nil {
		return Applied{}, err
	}
	if profile == nil {
		s.alert(ctx, subscriptionevents.AlertNoUser)
		return Applied{Outcome: entitlements.OutcomeNoUser}, nil
	}

	if reason, ours := supersededReason(sub); ours {
		if err := s.finishSupersede(ctx, profile, sub, reason); err != nil {
			return Applied{}, err
		}
		return Applied{UserID: profile.UserID, Outcome: entitlements.OutcomeApplied}, nil
	}

	duplicate, err := s.settleDuplicates(ctx, sub)
	if err != nil {
		return Applied{}, err
	}
	change := entitlements.Change{
		Source:     entitlements.SourceStripe,
		ExternalID: sub.ID,
		EventAt:    fetchedAt,
		Mutate:     subscriptionMutation(sub, pl),
		Event:      entitlements.Event{Source: origin.Source, EventType: origin.EventType},
	}
	if duplicate {
		return s.revoke(ctx, profile, change, entitlements.RevokeRefund, subscriptionevents.AlertDuplicatePurchase)
	}
	res, err := s.write(ctx, profile, changes(change))
	return s.applied(ctx, profile, res, err)
}

func changes(c ...entitlements.Change) entitlements.Builder {
	return func(entitlements.Cache, []entitlements.Grant) ([]entitlements.Change, error) { return c, nil }
}

func (s *Service) applied(ctx context.Context, profile *profiles.UserProfile, res entitlements.WriteResult, err error) (Applied, error) {
	if errors.Is(err, entitlements.ErrUserNotFound) {
		s.alert(ctx, subscriptionevents.AlertNoUser)
		return Applied{Outcome: entitlements.OutcomeNoUser}, nil
	}
	if err != nil {
		return Applied{}, err
	}
	out := Applied{UserID: profile.UserID, Outcome: entitlements.OutcomeApplied}
	if len(res.Outcomes) > 0 {
		out.Outcome = res.Outcomes[0]
	}
	if out.Outcome == entitlements.OutcomeRejected {
		s.alert(ctx, subscriptionevents.AlertRejected)
	}
	return out, nil
}

// revoke writes change's grant as revoked, creating it if the ledger has none.
// A revocation is a decision, not fetched state, so it is never stale.
func (s *Service) revoke(ctx context.Context, profile *profiles.UserProfile, change entitlements.Change, reason entitlements.RevokeReason, kind subscriptionevents.AlertKind) (Applied, error) {
	desired := change.Mutate
	res, err := s.write(ctx, profile, func(_ entitlements.Cache, grants []entitlements.Grant) ([]entitlements.Change, error) {
		c := change
		c.EventAt = s.now()
		for _, g := range grants {
			if g.Source == c.Source && g.ExternalID == c.ExternalID && g.LastEventAt.After(c.EventAt) {
				c.EventAt = g.LastEventAt
			}
		}
		c.Mutate = func(existing *entitlements.Grant) *entitlements.Grant {
			var g *entitlements.Grant
			if existing != nil {
				copied := *existing
				g = &copied
			} else {
				g = desired(nil)
			}
			if g != nil {
				revokeGrant(g, reason)
			}
			return g
		}
		return []entitlements.Change{c}, nil
	})
	out, err := s.applied(ctx, profile, res, err)
	if err != nil {
		return Applied{}, err
	}
	s.alert(ctx, kind)
	return out, nil
}

func revokeGrant(g *entitlements.Grant, reason entitlements.RevokeReason) {
	g.Status, g.RevokeReason = entitlements.StatusRevoked, reason
	g.GraceUntil, g.AutoRenew, g.InTrial = nil, false, false
}

// subscriptionMutation maps Stripe's state onto a grant. A revoked grant stays
// revoked: cancelling for a refund or dispute makes Stripe send further events.
func subscriptionMutation(sub Subscription, pl plan) func(*entitlements.Grant) *entitlements.Grant {
	return func(existing *entitlements.Grant) *entitlements.Grant {
		if existing != nil && existing.Status == entitlements.StatusRevoked {
			return nil
		}
		end, created := sub.CurrentPeriodEnd, sub.Created
		g := &entitlements.Grant{
			Tier:            pl.tier,
			ProductID:       pl.key,
			BillingInterval: pl.interval,
			Status:          entitlements.StatusExpired,
			PeriodEnd:       &end,
			AutoRenew:       sub.renewing(),
			HadTrial:        sub.HadTrial || sub.Status == statusTrialing,
			PurchasedAt:     &created,
		}
		switch sub.Status {
		case statusTrialing:
			g.Status, g.InTrial = entitlements.StatusActive, true
		case statusActive:
			g.Status = entitlements.StatusActive
		case statusPastDue:
			// Stripe moves the period on before payment succeeds, so the paid
			// period ends where the unpaid one starts.
			start := sub.CurrentPeriodStart
			until := start.Add(pastDueGrace)
			g.Status, g.PeriodEnd, g.GraceUntil = entitlements.StatusGrace, &start, &until
		default:
			g.AutoRenew = false
		}
		return g
	}
}

func live(sub Subscription) bool {
	return sub.Status == statusTrialing || sub.Status == statusActive || sub.Status == statusPastDue
}

func (s *Service) healthy(sub Subscription) bool {
	if sub.Status == statusPastDue {
		return s.now().Before(sub.CurrentPeriodStart.Add(pastDueGrace))
	}
	return live(sub)
}

func older(a, b Subscription) bool {
	if !a.Created.Equal(b.Created) {
		return a.Created.Before(b.Created)
	}
	return a.ID < b.ID
}

// settleDuplicates handles two Checkout Sessions both being completed. The
// oldest renewing subscription in good standing is kept: when sub is not it,
// sub is refunded and cancelled and duplicate is true. A renewing subscription
// left unpaid past its grace is cancelled once a healthy one exists.
func (s *Service) settleDuplicates(ctx context.Context, sub Subscription) (duplicate bool, err error) {
	if !live(sub) || !sub.renewing() {
		return false, nil
	}
	all, err := s.stripe.CustomerSubscriptions(ctx, sub.CustomerID)
	if err != nil {
		return false, err
	}
	var lapsed []string
	for _, o := range all {
		if o.ID == sub.ID || !live(o) || !o.renewing() {
			continue
		}
		switch {
		case !s.healthy(o):
			lapsed = append(lapsed, o.ID)
		case older(o, sub):
			// Refund first: a retry only reaches this while sub is still live.
			if err := s.refundInvoice(ctx, sub.LatestInvoiceID); err != nil {
				return false, err
			}
			if err := s.stripe.CancelSubscription(ctx, sub.ID); err != nil {
				return false, err
			}
			return true, nil
		}
	}
	if s.healthy(sub) {
		for _, id := range lapsed {
			if err := s.stripe.CancelSubscription(ctx, id); err != nil {
				return false, err
			}
		}
	}
	return false, nil
}

func (s *Service) refundInvoice(ctx context.Context, invoiceID string) error {
	if invoiceID == "" {
		return nil
	}
	payments, err := s.stripe.PaidPaymentIntents(ctx, invoiceID)
	if err != nil {
		return err
	}
	for _, pi := range payments {
		if err := s.refundInFull(ctx, pi); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) refundInFull(ctx context.Context, paymentIntentID string) error {
	if err := s.stripe.Refund(ctx, paymentIntentID, 0, idempotencyKey("refund", paymentIntentID)); err != nil {
		return fmt.Errorf("refund payment: %w", err)
	}
	return nil
}
