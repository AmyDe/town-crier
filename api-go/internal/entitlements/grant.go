// Package entitlements owns the per-source subscription ledger: one Grant per
// payment source, a pure Resolve that turns grants into the effective
// entitlement, and the Postgres store that persists grants and audit events.
package entitlements

import "time"

// Tier is a paid entitlement level. The zero value and TierFree grant nothing.
type Tier string

// Tier values; the strings match the stored column values.
const (
	TierFree     Tier = "Free"
	TierPersonal Tier = "Personal"
	TierPro      Tier = "Pro"
)

func (t Tier) rank() int {
	switch t {
	case TierPro:
		return 2
	case TierPersonal:
		return 1
	default:
		return 0
	}
}

// Source identifies where a grant was paid for.
type Source string

// Source values; the strings match the stored column values.
const (
	SourceApple          Source = "apple"
	SourceAppleLifetime  Source = "apple_lifetime"
	SourceStripe         Source = "stripe"
	SourceStripeLifetime Source = "stripe_lifetime"
	SourceOfferCode      Source = "offer_code"
	SourceAdmin          Source = "admin"
	SourceGoogle         Source = "google"
	SourceGoogleLifetime Source = "google_lifetime"
)

// Status is the lifecycle state of a grant.
type Status string

// Status values; the strings match the stored column values.
const (
	StatusActive  Status = "active"
	StatusGrace   Status = "grace"
	StatusExpired Status = "expired"
	StatusRevoked Status = "revoked"
)

// Interval is a grant's billing interval. The empty value means none
// (offer code, admin).
type Interval string

// Interval values; the strings match the stored column values.
const (
	IntervalMonth    Interval = "month"
	IntervalYear     Interval = "year"
	IntervalLifetime Interval = "lifetime"
)

// RevokeReason records why a grant was revoked.
type RevokeReason string

// RevokeReason values; the strings match the stored column values.
const (
	RevokeRefund       RevokeReason = "refund"
	RevokeRevoke       RevokeReason = "revoke"
	RevokeDispute      RevokeReason = "dispute"
	RevokeNonUKCard    RevokeReason = "non_uk_card"
	RevokeOverlapApple RevokeReason = "overlap_apple"
	RevokeErasure      RevokeReason = "erasure"
	RevokeAdmin        RevokeReason = "admin"
	// RevokeOverlapGoogle ends a subscription that a Google Play purchase covers.
	RevokeOverlapGoogle RevokeReason = "overlap_google"
)

// renewalLeeway is the access extension after period_end for Stripe and Google
// Play subscriptions, so a late renewal message does not cut off a paying user.
const renewalLeeway = 24 * time.Hour

// Grant is one entitlement paid for through one source. (Source, ExternalID)
// is unique. ID, CreatedAt and UpdatedAt are set by the store; values passed to
// it are ignored.
type Grant struct {
	ID              int64
	UserID          string
	Source          Source
	ExternalID      string
	Tier            Tier
	ProductID       string
	BillingInterval Interval
	Status          Status
	PeriodEnd       *time.Time
	GraceUntil      *time.Time
	AutoRenew       bool
	InTrial         bool
	HadTrial        bool
	PurchasedAt     *time.Time
	RevokeReason    RevokeReason
	LastEventAt     time.Time
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// IsLifetime reports whether the grant never expires.
func (g Grant) IsLifetime() bool { return g.BillingInterval == IntervalLifetime }

func (g Grant) canBeOpenEnded() bool {
	return g.Source == SourceAdmin || g.Source == SourceOfferCode
}

func (g Grant) leeway() time.Duration {
	if g.Source == SourceStripe || g.Source == SourceGoogle {
		return renewalLeeway
	}
	return 0
}

// GivesAccessAt reports whether the grant entitles its user to its tier at
// now. Only active and grace grants can; lifetime grants always do, others
// until period_end (plus 24 hours for Stripe and Google Play) or grace_until. With no
// period_end and no grace_until, an admin or offer-code grant has no end and
// any other non-lifetime grant gives no access.
func (g Grant) GivesAccessAt(now time.Time) bool {
	if g.Status != StatusActive && g.Status != StatusGrace {
		return false
	}
	end, bounded := g.effectiveEnd()
	return !bounded || end.After(now)
}

// effectiveEnd returns the instant access stops; bounded is false when access
// never ends. A payment grant with no recorded end returns the zero time, so a
// missed cancellation cannot give access for ever.
func (g Grant) effectiveEnd() (end time.Time, bounded bool) {
	if g.IsLifetime() {
		return time.Time{}, false
	}
	if g.PeriodEnd == nil && g.GraceUntil == nil && g.canBeOpenEnded() {
		return time.Time{}, false
	}
	if g.PeriodEnd != nil {
		end = g.PeriodEnd.Add(g.leeway())
	}
	if g.GraceUntil != nil && g.GraceUntil.After(end) {
		end = *g.GraceUntil
	}
	return end, true
}
