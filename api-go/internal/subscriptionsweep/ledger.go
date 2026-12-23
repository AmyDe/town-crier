package subscriptionsweep

import (
	"context"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
)

// Option configures New.
type Option func(*Handler)

type ledgerRefresher interface {
	Refresh(ctx context.Context, userID string) (entitlements.WriteResult, error)
}

// WithLedger is primary ledger mode: a lapsed user with grants has the users
// row rewritten from them, and one with none is downgraded as before.
func WithLedger(l ledgerRefresher) Option {
	return func(h *Handler) { h.ledger = l }
}

// WithShadow mirrors downgrades into the subscription ledger. A nil Shadow
// leaves the ledger off.
func WithShadow(s *entitlements.Shadow) Option {
	return func(h *Handler) { h.shadow = s }
}

const sweepEventType = "subscription_sweep"

// recordSweep expires the user's lapsed grants. Stripe grants are left to
// Stripe's own events.
func (h *Handler) recordSweep(ctx context.Context, userID string) {
	now := h.now()
	event := entitlements.Event{Source: entitlements.EventSourceReconcile, EventType: sweepEventType}
	h.shadow.ApplyFunc(ctx, userID, event.Source, event.EventType,
		func(_ entitlements.Cache, grants []entitlements.Grant) ([]entitlements.Change, error) {
			var changes []entitlements.Change
			for _, g := range grants {
				if !lapsed(g) || g.GivesAccessAt(now) {
					continue
				}
				// Keeping the grant's own event time stops a delayed source event
				// from looking stale.
				changes = append(changes, entitlements.Change{
					Source:          g.Source,
					ExternalID:      g.ExternalID,
					EventAt:         g.LastEventAt,
					KeepLastEventAt: true,
					Mutate:          expire,
					Event:           event,
				})
			}
			if len(changes) == 0 {
				changes = []entitlements.Change{{Source: entitlements.SourceAdmin, EventAt: now, Event: event}}
			}
			return changes, nil
		})
}

// lapsed reports whether the sweep may expire g once it gives no access.
func lapsed(g entitlements.Grant) bool {
	switch g.Source {
	case entitlements.SourceApple, entitlements.SourceOfferCode, entitlements.SourceAdmin:
		return !g.IsLifetime() && (g.Status == entitlements.StatusActive || g.Status == entitlements.StatusGrace)
	default:
		return false
	}
}

func expire(g *entitlements.Grant) *entitlements.Grant {
	if g == nil {
		return nil
	}
	g.Status, g.GraceUntil, g.InTrial = entitlements.StatusExpired, nil, false
	return g
}
