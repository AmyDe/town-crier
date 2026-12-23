package admin

import (
	"context"

	"github.com/google/uuid"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

// Option configures Routes.
type Option func(*handler)

// WithShadow mirrors admin grants into the subscription ledger. A nil Shadow
// leaves the ledger off.
func WithShadow(s *entitlements.Shadow) Option {
	return func(h *handler) { h.shadow = s }
}

// recordGrant makes the ledger's admin and offer-code grants say what the
// endpoint set. Apple and Stripe grants are not ours to cancel.
func (h *handler) recordGrant(ctx context.Context, userID string, tier profiles.SubscriptionTier) {
	eventType := "grant"
	if tier == profiles.TierFree {
		eventType = "grant_free"
	}
	now := h.now()
	event := entitlements.Event{Source: entitlements.EventSourceAdmin, EventType: eventType}
	h.shadow.ApplyFunc(ctx, userID, event.Source, eventType,
		func(_ entitlements.Cache, grants []entitlements.Grant) ([]entitlements.Change, error) {
			var changes []entitlements.Change
			if tier.IsPaid() {
				changes = append(changes, entitlements.Change{
					Source:     entitlements.SourceAdmin,
					ExternalID: uuid.NewString(),
					EventAt:    now,
					Mutate: func(*entitlements.Grant) *entitlements.Grant {
						end := profiles.AdminGrantExpiry
						return &entitlements.Grant{
							Tier:      entitlements.Tier(tier.String()),
							Status:    entitlements.StatusActive,
							PeriodEnd: &end,
						}
					},
					Event: event,
				})
			}
			for _, g := range grants {
				ours := g.Source == entitlements.SourceAdmin || g.Source == entitlements.SourceOfferCode
				if !ours || (g.Status != entitlements.StatusActive && g.Status != entitlements.StatusGrace) {
					continue
				}
				changes = append(changes, entitlements.Change{
					Source:     g.Source,
					ExternalID: g.ExternalID,
					EventAt:    now,
					Mutate:     revokeByAdmin,
					Event:      event,
				})
			}
			if len(changes) == 0 {
				changes = []entitlements.Change{{Source: entitlements.SourceAdmin, EventAt: now, Event: event}}
			}
			return changes, nil
		})
}

func revokeByAdmin(g *entitlements.Grant) *entitlements.Grant {
	if g == nil {
		return nil
	}
	g.Status, g.RevokeReason, g.AutoRenew = entitlements.StatusRevoked, entitlements.RevokeAdmin, false
	return g
}
