package offercodes

import (
	"context"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
)

// Option configures Routes.
type Option func(*handler)

// WithShadow mirrors redemptions into the subscription ledger. A nil Shadow
// leaves the ledger off.
func WithShadow(s *entitlements.Shadow) Option {
	return func(h *handler) { h.shadow = s }
}

// GrantKey is the ledger external id of userID's redemption of code. A code can
// be redeemed by many users, so the code alone is not unique.
func GrantKey(code, userID string) string { return code + ":" + userID }

func (h *handler) recordRedemption(ctx context.Context, userID string, code OfferCode, eventType string, eventAt, expiry time.Time) {
	h.shadow.Apply(ctx, userID, entitlements.Change{
		Source:     entitlements.SourceOfferCode,
		ExternalID: GrantKey(code.Code, userID),
		EventAt:    eventAt,
		Mutate: func(*entitlements.Grant) *entitlements.Grant {
			return &entitlements.Grant{
				Tier:      entitlements.Tier(code.Tier.String()),
				Status:    entitlements.StatusActive,
				PeriodEnd: &expiry,
			}
		},
		Event: entitlements.Event{Source: entitlements.EventSourceOfferCode, EventType: eventType},
	})
}
