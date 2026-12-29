// Package erasure holds the single shared GDPR Art. 17 account-erasure cascade
// run by every account-deletion entry point: the dormant-cleanup worker
// (WORKER_MODE=dormant-cleanup), DELETE /v1/me and the admin
// POST /v1/admin/users/erase.
//
// The package is deliberately stdlib-only so profiles can import it without an
// import cycle; the profile-absent tolerance is injected as
// Deleters.ProfileAbsent so erasure needs no concrete sentinel error.
package erasure

import (
	"context"
	"fmt"
)

// ChildDeleter erases every document a single per-user container holds for the
// account being deleted. Each store tolerates a 404 on an individual delete
// internally, so any error returned here is real and must abort the cascade.
type ChildDeleter interface {
	DeleteAllByUserID(ctx context.Context, userID string) error
}

// RedemptionAnonymiser scrubs the redeemer back-reference from every offer code
// the user redeemed (UK GDPR Art. 17), without deleting the code document — the
// code belongs to the admin campaign and its consumed state must survive so it
// can't be re-redeemed.
type RedemptionAnonymiser interface {
	AnonymiseRedemptionsByUserID(ctx context.Context, userID string) error
}

// BillingEraser removes the user from the payment provider: live subscriptions
// cancelled and the customer record deleted. It must succeed for a user who
// never paid, and reads the profile, so it runs before the profile delete.
type BillingEraser interface {
	EraseBilling(ctx context.Context, userID string) error
}

// BillingErasers returns a BillingEraser that runs each of erasers in order and
// stops at the first failure.
func BillingErasers(erasers ...BillingEraser) BillingEraser {
	return billingErasers(erasers)
}

type billingErasers []BillingEraser

func (b billingErasers) EraseBilling(ctx context.Context, userID string) error {
	for _, e := range b {
		if err := e.EraseBilling(ctx, userID); err != nil {
			return err
		}
	}
	return nil
}

// ProfileDeleter erases the user profile document itself.
type ProfileDeleter interface {
	Delete(ctx context.Context, userID string) error
}

// Auth0Deleter removes the user from Auth0 via the Management (M2M) API.
type Auth0Deleter interface {
	DeleteUser(ctx context.Context, userID string) error
}

// Deleters bundles every erasure step in the fixed order Cascade invokes them.
// ProfileAbsent reports whether a profile-delete error means "the profile was
// already gone" (a concurrent delete between scan and cascade), so the cascade
// tolerates it and still proceeds to Auth0; a nil predicate treats every
// profile-delete error as fatal.
type Deleters struct {
	Notifications       ChildDeleter
	WatchZones          ChildDeleter
	SavedApplications   ChildDeleter
	DeviceRegistrations ChildDeleter
	NotificationState   ChildDeleter
	Webhooks            ChildDeleter
	OfferCodes          RedemptionAnonymiser
	Billing             BillingEraser
	SubscriptionLedger  ChildDeleter
	Profile             ProfileDeleter
	Auth0               Auth0Deleter
	ProfileAbsent       func(error) bool
}

// Cascade runs the full GDPR Art. 17 erasure for one user in the fixed safety
// order: every per-user child store first (notifications, watch zones, saved
// applications, device registrations, notification-state watermark, webhook
// endpoint and its deliveries), then offer-code redemption anonymisation, then
// billing at the payment provider, then the subscription ledger's grants and events, then the profile document, then
// the ledger again, then (last) the Auth0 user. The second ledger pass removes
// rows written between the first and the profile delete; no ledger write can
// succeed once the profile is gone.
//
// Ordering is the safety contract: every personal-data scrub first runs before
// the profile, so a mid-cascade failure leaves the profile present (the account
// stays retryable rather than half-erased); Auth0 is deleted last so an Auth0
// Management-API failure can never strand un-erased data. A profile delete
// that reports the profile is already gone (per Deleters.ProfileAbsent) is
// tolerated, so a retry after a failed second ledger pass or Auth0 delete runs
// to completion. Offer codes are anonymised, not deleted (see
// RedemptionAnonymiser).
func Cascade(ctx context.Context, userID string, d Deleters) error {
	if err := d.Notifications.DeleteAllByUserID(ctx, userID); err != nil {
		return fmt.Errorf("delete notifications: %w", err)
	}
	if err := d.WatchZones.DeleteAllByUserID(ctx, userID); err != nil {
		return fmt.Errorf("delete watch zones: %w", err)
	}
	if err := d.SavedApplications.DeleteAllByUserID(ctx, userID); err != nil {
		return fmt.Errorf("delete saved applications: %w", err)
	}
	if err := d.DeviceRegistrations.DeleteAllByUserID(ctx, userID); err != nil {
		return fmt.Errorf("delete device registrations: %w", err)
	}
	if err := d.NotificationState.DeleteAllByUserID(ctx, userID); err != nil {
		return fmt.Errorf("delete notification state: %w", err)
	}
	if err := d.Webhooks.DeleteAllByUserID(ctx, userID); err != nil {
		return fmt.Errorf("delete webhook: %w", err)
	}
	if err := d.OfferCodes.AnonymiseRedemptionsByUserID(ctx, userID); err != nil {
		return fmt.Errorf("anonymise offer-code redemptions: %w", err)
	}
	if err := d.Billing.EraseBilling(ctx, userID); err != nil {
		return fmt.Errorf("erase billing: %w", err)
	}
	if err := d.SubscriptionLedger.DeleteAllByUserID(ctx, userID); err != nil {
		return fmt.Errorf("delete subscription ledger: %w", err)
	}
	if err := d.Profile.Delete(ctx, userID); err != nil && (d.ProfileAbsent == nil || !d.ProfileAbsent(err)) {
		return fmt.Errorf("delete profile: %w", err)
	}
	if err := d.SubscriptionLedger.DeleteAllByUserID(ctx, userID); err != nil {
		return fmt.Errorf("delete subscription ledger after profile: %w", err)
	}
	if err := d.Auth0.DeleteUser(ctx, userID); err != nil {
		return fmt.Errorf("delete auth0 user: %w", err)
	}
	return nil
}

// byUserIDDeleter is the notification-state store's own delete contract. It holds
// one watermark document per user, so DeleteByUserID erases everything the user
// owns there.
type byUserIDDeleter interface {
	DeleteByUserID(ctx context.Context, userID string) error
}

// NotificationStateChild adapts the notification-state store, which holds one
// watermark document per user, to ChildDeleter.
func NotificationStateChild(s byUserIDDeleter) ChildDeleter {
	return notificationStateChild{s: s}
}

type notificationStateChild struct{ s byUserIDDeleter }

func (a notificationStateChild) DeleteAllByUserID(ctx context.Context, userID string) error {
	return a.s.DeleteByUserID(ctx, userID)
}
