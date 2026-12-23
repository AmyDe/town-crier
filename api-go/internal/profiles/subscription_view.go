package profiles

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/platform"
)

// Subscription sources derived from the profile. The strings are the wire values
// of subscriptionSource.
const (
	appStoreProductPrefix = "uk.towncrierapp."

	sourceApple          = "apple"
	sourceAppleLifetime  = "apple_lifetime"
	sourceStripe         = "stripe"
	sourceStripeLifetime = "stripe_lifetime"
	sourceOfferCode      = "offer_code"
	sourceAdmin          = "admin"
)

// SubscriptionReader reports the winning paid entitlement from a source other
// than the profile itself. An empty source means it holds none. periodEnd is
// the end of the paid period, without any access leeway, and nil for lifetime.
type SubscriptionReader interface {
	ActiveSubscription(ctx context.Context, userID string) (source string, autoRenew bool, periodEnd *time.Time, err error)
}

// Option configures Routes.
type Option func(*handler)

// WithSubscriptionReader makes /v1/me take subscriptionSource,
// subscriptionAutoRenew and subscriptionPeriodEnd from r. Without it they are
// derived from the profile.
func WithSubscriptionReader(r SubscriptionReader) Option {
	return func(h *handler) { h.subscriptions = r }
}

type subscriptionView struct {
	source    string
	autoRenew bool
	periodEnd *time.Time
}

// subscriptionView derives the winning entitlement from the stored columns. An
// product id marks a paid subscription (Stripe plan keys carry no App Store
// prefix): offer codes and admin grants clear it, whereas the original
// transaction id outlives the subscription. Only Stripe grants a lifetime with
// no Apple transaction id.
func (p *UserProfile) subscriptionView(now time.Time) subscriptionView {
	paid := p.subscriptionTier(now)
	switch {
	case p.EffectiveTier(now) == TierFree:
		return subscriptionView{}
	case p.LifetimeTier >= paid && p.LifetimeOriginalTransactionID == nil:
		return subscriptionView{source: sourceStripeLifetime}
	case p.LifetimeTier >= paid:
		return subscriptionView{source: sourceAppleLifetime}
	case p.SubscriptionProductID != nil:
		// Unknown counts as renewing, which stops a second purchase.
		autoRenew := p.SubscriptionAutoRenew == nil || *p.SubscriptionAutoRenew
		source := sourceApple
		if !strings.HasPrefix(*p.SubscriptionProductID, appStoreProductPrefix) {
			source = sourceStripe
		}
		return subscriptionView{source: source, autoRenew: autoRenew, periodEnd: p.SubscriptionExpiry}
	case p.SubscriptionExpiry == nil || p.SubscriptionExpiry.Equal(AdminGrantExpiry):
		return subscriptionView{source: sourceAdmin, periodEnd: p.SubscriptionExpiry}
	default:
		return subscriptionView{source: sourceOfferCode, periodEnd: p.SubscriptionExpiry}
	}
}

func (h *handler) profileResult(ctx context.Context, p *UserProfile) (profileResult, error) {
	now := h.now()
	res := profileResult{
		UserID:             p.UserID,
		PushEnabled:        p.Preferences.PushEnabled,
		DigestDay:          weekdayName(p.Preferences.DigestDay),
		EmailDigestEnabled: p.Preferences.EmailDigestEnabled,
		SavedDecisionPush:  p.Preferences.SavedDecisionPush,
		SavedDecisionEmail: p.Preferences.SavedDecisionEmail,
		Tier:               p.EffectiveTier(now).String(),
		AppAccountToken:    p.AppAccountToken,
	}

	view := p.subscriptionView(now)
	if view.source != "" && h.subscriptions != nil {
		source, autoRenew, periodEnd, err := h.subscriptions.ActiveSubscription(ctx, p.UserID)
		if err != nil {
			return profileResult{}, fmt.Errorf("read subscription: %w", err)
		}
		if source != "" {
			view = subscriptionView{source: source, autoRenew: autoRenew, periodEnd: periodEnd}
		}
	}
	if view.source == "" {
		return res, nil
	}
	res.SubscriptionSource = &view.source
	res.SubscriptionAutoRenew = view.autoRenew
	// The admin grant's far-future expiry means no end.
	if view.periodEnd != nil && !view.periodEnd.Equal(AdminGrantExpiry) {
		res.SubscriptionPeriodEnd = platform.DotNetTimePtr(view.periodEnd)
	}
	return res, nil
}
