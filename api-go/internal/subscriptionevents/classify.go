package subscriptionevents

import "github.com/AmyDe/town-crier/api-go/internal/profiles"

// EventType names a kind of subscription change.
type EventType string

// EventType values as they appear on the wire.
const (
	EventTrialStarted   EventType = "trial_started"
	EventTrialConverted EventType = "trial_converted"
	EventPaidStarted    EventType = "paid_started"
	EventUpgraded       EventType = "upgraded"
	EventDowngraded     EventType = "downgraded"
	EventPlanChanged    EventType = "plan_changed"
	EventRevertedToFree EventType = "reverted_to_free"
	// EventRenewalCancelled and EventRenewalResumed report auto-renew turned off
	// or back on while the tier and plan stay the same.
	EventRenewalCancelled EventType = "renewal_cancelled"
	EventRenewalResumed   EventType = "renewal_resumed"
	// EventBillingAlert asks the owner to look at a billing problem. It carries
	// no tier change: the from and to fields are empty.
	EventBillingAlert EventType = "billing_alert"
)

// AlertKind names why a billing_alert was sent.
type AlertKind string

// AlertKind values as they appear on the wire.
const (
	AlertNoUser            AlertKind = "no_user"
	AlertRejected          AlertKind = "rejected"
	AlertNonUKRefund       AlertKind = "non_uk_card_refund"
	AlertDispute           AlertKind = "dispute"
	AlertDuplicatePurchase AlertKind = "duplicate_purchase_refund"
	// AlertOverlapCancelled: a Stripe subscription was cancelled, and any
	// unused part refunded, because another purchase covers the user.
	AlertOverlapCancelled AlertKind = "overlap_cancelled"
	AlertOverlapFailed    AlertKind = "overlap_failed"
	AlertOverlapLifetime  AlertKind = "overlap_stripe_lifetime"
	// AlertChargebackReview: Google asks for a comment on a chargeback.
	AlertChargebackReview AlertKind = "chargeback_review"
	// AlertStoreOverlap: purchases in two stores need a manual refund.
	AlertStoreOverlap AlertKind = "store_overlap"
	// AlertUnacknowledgedRefund: Google refunded a purchase that was not
	// acknowledged in time.
	AlertUnacknowledgedRefund AlertKind = "unacknowledged_refund"
)

// Source names the code path that made a change.
type Source string

// Source values as they appear on the wire.
const (
	SourceAppStore   Source = "app_store"
	SourceOfferCode  Source = "offer_code"
	SourceAdmin      Source = "admin"
	SourceSweep      Source = "sweep"
	SourceStripe     Source = "stripe"
	SourceGooglePlay Source = "google_play"
)

// Classify turns a before/after snapshot pair into an event. ok is false when
// the change is not worth reporting (no difference, a renewal, a grace entry).
func Classify(before, after Snapshot) (EventType, bool) {
	switch {
	case before == after:
		return "", false
	case after.Tier == profiles.TierFree && before.Tier != profiles.TierFree:
		return EventRevertedToFree, true
	case before.Tier == profiles.TierFree && after.Tier != profiles.TierFree:
		if after.InTrial {
			return EventTrialStarted, true
		}
		return EventPaidStarted, true
	case before.Tier == profiles.TierFree:
		return "", false
	case after.Tier > before.Tier:
		return EventUpgraded, true
	case after.Tier < before.Tier:
		return EventDowngraded, true
	case before.InTrial && !after.InTrial:
		return EventTrialConverted, true
	case before.Plan != after.Plan:
		return EventPlanChanged, true
	case !before.Cancelled && after.Cancelled:
		return EventRenewalCancelled, true
	case before.Cancelled && !after.Cancelled:
		return EventRenewalResumed, true
	default:
		return "", false
	}
}
