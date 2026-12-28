package offercodes

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

type ledgerWriter interface {
	Write(ctx context.Context, userID string, build entitlements.Builder) (entitlements.WriteResult, error)
}

// WithLedger is primary ledger mode: redemptions write only through the ledger,
// which derives the users row, and a ledger failure fails the request.
func WithLedger(l ledgerWriter) Option {
	return func(h *handler) { h.ledger = l }
}

func offerChange(userID string, code OfferCode, eventType string, eventAt, expiry time.Time) entitlements.Change {
	return entitlements.Change{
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
	}
}

func (h *handler) redeemPrimary(w http.ResponseWriter, r *http.Request, profile *profiles.UserProfile, code OfferCode, now time.Time) {
	expiry := now.AddDate(0, 0, code.DurationDays)
	change := offerChange(profile.UserID, code, "redeem", now, expiry)
	res, err := h.ledger.Write(r.Context(), profile.UserID, func(entitlements.Cache, []entitlements.Grant) ([]entitlements.Change, error) {
		return []entitlements.Change{change}, nil
	})
	if err != nil {
		h.serverError(w, r, "write subscription ledger", err)
		return
	}
	before, written := *profile, *profile
	before.ApplyLedger(res.Before)
	written.ApplyLedger(res.After)
	if h.notifier != nil {
		h.notifier.Changed(r.Context(), subscriptionevents.SnapshotOf(&before), subscriptionevents.SnapshotOf(&written), subscriptionevents.SourceOfferCode)
	}
	h.writeGranted(w, r, &written, expiry)
}

// healPrimary creates the grant only when the ledger holds none for this
// redemption, so a revoked grant stays revoked.
func (h *handler) healPrimary(w http.ResponseWriter, r *http.Request, userID string, code OfferCode, redeemedAt, now time.Time) {
	profile, err := h.profiles.Get(r.Context(), userID)
	if err != nil {
		h.serverError(w, r, "load profile", err)
		return
	}
	expiry := redeemedAt.AddDate(0, 0, code.DurationDays)
	res, err := h.ledger.Write(r.Context(), userID, func(cache entitlements.Cache, grants []entitlements.Grant) ([]entitlements.Change, error) {
		key := GrantKey(code.Code, userID)
		change := offerChange(userID, code, "heal", redeemedAt, expiry)
		for _, g := range grants {
			if g.Source != entitlements.SourceOfferCode || g.ExternalID != key {
				continue
			}
			if g.Status != entitlements.StatusActive {
				return nil, errGrantNotHealable
			}
			change.Mutate = nil
			return []entitlements.Change{change}, nil
		}
		current := *profile
		current.ApplyLedger(cache)
		if !covers(&current, code.Tier, expiry) {
			if current.EffectiveTier(now).IsPaid() {
				return nil, errGrantNotHealable
			}
			change.EventAt = now
		}
		return []entitlements.Change{change}, nil
	})
	if errors.Is(err, errGrantNotHealable) {
		h.writeCodeAlreadyRedeemed(r, w, code.Code)
		return
	}
	if err != nil {
		h.serverError(w, r, "write subscription ledger", err)
		return
	}
	written := *profile
	written.ApplyLedger(res.After)
	h.writeGranted(w, r, &written, expiry)
}

func covers(p *profiles.UserProfile, tier profiles.SubscriptionTier, expiry time.Time) bool {
	return p.Tier > tier || (p.Tier == tier && p.SubscriptionExpiry != nil && !p.SubscriptionExpiry.Before(expiry))
}

func (h *handler) writeGranted(w http.ResponseWriter, r *http.Request, p *profiles.UserProfile, codeExpiry time.Time) {
	h.syncAuth0(r.Context(), p)
	if p.SubscriptionExpiry != nil {
		codeExpiry = *p.SubscriptionExpiry
	}
	h.writeJSON(r, w, redeemResponse{Tier: p.Tier.String(), ExpiresAt: platform.DotNetTime(codeExpiry)})
}
