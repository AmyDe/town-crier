package admin

import (
	"context"

	"github.com/google/uuid"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

// Option configures Routes.
type Option func(*handler)

type ledgerWriter interface {
	Write(ctx context.Context, userID string, build entitlements.Builder) (entitlements.WriteResult, error)
}

// WithLedger is primary ledger mode: admin grants write only through the
// ledger, which derives the users row, and a ledger failure fails the request.
func WithLedger(l ledgerWriter) Option {
	return func(h *handler) { h.ledger = l }
}

// WithShadow mirrors admin grants into the subscription ledger. A nil Shadow
// leaves the ledger off.
func WithShadow(s *entitlements.Shadow) Option {
	return func(h *handler) { h.shadow = s }
}

// recordGrant mirrors the endpoint's change into the ledger in shadow mode.
func (h *handler) recordGrant(ctx context.Context, userID string, tier profiles.SubscriptionTier) {
	build := h.adminChanges(tier)
	h.shadow.ApplyFunc(ctx, userID, entitlements.EventSourceAdmin, grantEventType(tier), build)
}

func grantEventType(tier profiles.SubscriptionTier) string {
	if tier == profiles.TierFree {
		return "grant_free"
	}
	return "grant"
}

// adminChanges makes the ledger's admin and offer-code grants say what the
// endpoint set. Apple and Stripe grants are not ours to cancel.
func (h *handler) adminChanges(tier profiles.SubscriptionTier) entitlements.Builder {
	now := h.now()
	event := entitlements.Event{Source: entitlements.EventSourceAdmin, EventType: grantEventType(tier)}
	return func(_ entitlements.Cache, grants []entitlements.Grant) ([]entitlements.Change, error) {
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
	}
}

func revokeByAdmin(g *entitlements.Grant) *entitlements.Grant {
	if g == nil {
		return nil
	}
	g.Status, g.RevokeReason, g.AutoRenew = entitlements.StatusRevoked, entitlements.RevokeAdmin, false
	return g
}
