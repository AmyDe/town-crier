package subscriptions

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

// NotificationProcessor verifies, dedupes and applies one App Store Server
// Notification JWS. It is the single idempotency choke point shared by the
// live webhook and the appstorereconcile worker, so a reconciled notification
// can never double-apply against a concurrent live delivery.
type NotificationProcessor struct {
	verifier            jwsVerifier
	profilesByTxn       profileByTxn
	auth0               tierSync
	idempotency         idempotencyStore
	bundleID            string
	allowedEnvironments []string
	notifier            subscriptionNotifier
	logger              *slog.Logger
	shadow              *entitlements.Shadow
	primary             *primaryLookup
	ledger              ledgerWriter
	appleActivated      func(ctx context.Context, userID string)
	now                 func() time.Time
}

// NewNotificationProcessor builds a processor over the given collaborators.
func NewNotificationProcessor(verifier jwsVerifier, profilesByTxn profileByTxn, auth0 tierSync, idempotency idempotencyStore, bundleID string, allowedEnvironments []string, notifier subscriptionNotifier, logger *slog.Logger, opts ...Option) *NotificationProcessor {
	o := applyOptions(opts)
	return &NotificationProcessor{
		verifier:            verifier,
		profilesByTxn:       profilesByTxn,
		auth0:               auth0,
		idempotency:         idempotency,
		bundleID:            bundleID,
		allowedEnvironments: allowedEnvironments,
		notifier:            notifier,
		logger:              logger,
		shadow:              o.shadow,
		primary:             o.primary,
		ledger:              o.ledger,
		appleActivated:      o.appleActivated,
		now:                 time.Now,
	}
}

// Process verifies, dedupes and applies one App Store notification JWS. wasNew
// reports whether this call actually mutated the profile: false for an
// already-processed duplicate, an unknown subscriber, an environment mismatch,
// a bundle ID mismatch, or a no-change event (e.g. a downgrade
// DID_CHANGE_RENEWAL_PREF). It is informational only; callers must not use it
// to decide whether to retry.
func (p *NotificationProcessor) Process(ctx context.Context, signedPayload string) (bool, error) {
	outerJSON, err := p.verifier.VerifyAndDecode(signedPayload)
	if err != nil {
		return false, err
	}
	notification, err := DecodeNotification(outerJSON)
	if err != nil {
		return false, err
	}

	// Stamped before the idempotency and ignore logic so notifications we go on
	// to ignore are still visible. Enum strings only, no PII.
	span := trace.SpanFromContext(ctx)
	span.SetAttributes(attribute.String("assn.notification_type", notification.NotificationType))
	if notification.Subtype != "" {
		span.SetAttributes(attribute.String("assn.subtype", notification.Subtype))
	}

	processed, err := p.idempotency.IsProcessed(ctx, notification.NotificationUUID)
	if err != nil {
		return false, fmt.Errorf("check notification idempotency: %w", err)
	}
	if processed {
		return false, nil
	}

	txnJSON, err := p.verifier.VerifyAndDecode(notification.SignedTransactionInfo)
	if err != nil {
		return false, err
	}
	txn, err := DecodeTransaction(txnJSON)
	if err != nil {
		return false, err
	}

	if txn.BundleID != p.bundleID {
		p.logger.WarnContext(ctx, "notification bundle id mismatch",
			"notificationType", notification.NotificationType, "bundleId", txn.BundleID)
		if err := p.idempotency.MarkProcessed(ctx, notification.NotificationUUID); err != nil {
			return false, fmt.Errorf("mark notification processed: %w", err)
		}
		return false, nil
	}

	if renewal, ok := p.resolveRenewalInfo(ctx, notification); ok {
		notification.AutoRenew = &renewal.AutoRenewEnabled
		notification.GracePeriodExpiresDate = renewal.GracePeriodExpiresDate
	}
	if entersGrace(notification) && notification.GracePeriodExpiresDate.IsZero() {
		p.logger.WarnContext(ctx, "grace period end unavailable, using transaction expiry",
			"notificationType", notification.NotificationType)
	}

	wasNew := false
	err = profiles.RetryOnConflict(ctx, profiles.DefaultSaveAttempts, func(ctx context.Context) error {
		var err error
		wasNew, err = p.applyToSubscriber(ctx, notification, txn)
		return err
	})
	if err != nil {
		return false, err
	}

	if err := p.idempotency.MarkProcessed(ctx, notification.NotificationUUID); err != nil {
		return false, fmt.Errorf("mark notification processed: %w", err)
	}
	return wasNew, nil
}

// resolveRenewalInfo verifies and decodes the optional signedRenewalInfo.
// Renewal info is auxiliary, so a failure must never fail the notification.
func (p *NotificationProcessor) resolveRenewalInfo(ctx context.Context, notification DecodedNotification) (DecodedRenewalInfo, bool) {
	if notification.SignedRenewalInfo == "" {
		return DecodedRenewalInfo{}, false
	}
	renewalJSON, err := p.verifier.VerifyAndDecode(notification.SignedRenewalInfo)
	if err != nil {
		p.logger.WarnContext(ctx, "renewal info verification failed",
			"notificationType", notification.NotificationType, "error", err)
		return DecodedRenewalInfo{}, false
	}
	renewal, err := DecodeRenewalInfo(renewalJSON)
	if err != nil {
		p.logger.WarnContext(ctx, "renewal info decode failed",
			"notificationType", notification.NotificationType, "error", err)
		return DecodedRenewalInfo{}, false
	}
	return renewal, true
}

func entersGrace(n DecodedNotification) bool {
	return n.NotificationType == "DID_FAIL_TO_RENEW" && n.Subtype == "GRACE_PERIOD"
}

func graceEnd(n DecodedNotification, txn DecodedTransaction) time.Time {
	if n.GracePeriodExpiresDate.IsZero() {
		return txn.ExpiresDate
	}
	return n.GracePeriodExpiresDate
}

func activateSubscription(profile *profiles.UserProfile, notification DecodedNotification, txn DecodedTransaction) (bool, error) {
	tier, err := TierForProduct(txn.ProductID)
	if err != nil {
		return false, err
	}
	profile.ActivateAppStoreSubscription(tier, txn.ExpiresDate, txn.ProductID, txn.IsFreeTrial())
	if notification.AutoRenew != nil {
		profile.SetAutoRenew(*notification.AutoRenew)
	}
	return true, nil
}

// applyNotification reports whether any state changed, so a no-change event
// skips save and sync.
func applyNotification(profile *profiles.UserProfile, notification DecodedNotification, txn DecodedTransaction) (bool, error) {
	if txn.Type == TransactionTypeNonConsumable {
		return applyLifetimeNotification(profile, notification, txn)
	}

	switch notification.NotificationType {
	case "SUBSCRIBED", "OFFER_REDEEMED", "DID_RENEW":
		return activateSubscription(profile, notification, txn)

	case "DID_CHANGE_RENEWAL_STATUS":
		if notification.AutoRenew == nil {
			return false, nil
		}
		return profile.SetAutoRenew(*notification.AutoRenew), nil

	case "DID_CHANGE_RENEWAL_PREF":
		if notification.Subtype == "UPGRADE" {
			return activateSubscription(profile, notification, txn)
		}
		// DOWNGRADE: no state change — it takes effect at the next renewal.
		return false, nil

	case "DID_FAIL_TO_RENEW":
		if entersGrace(notification) {
			profile.EnterGracePeriod(graceEnd(notification, txn))
			return true, nil
		}
		profile.ExpireSubscription()
		return true, nil

	case "EXPIRED", "GRACE_PERIOD_EXPIRED", "REFUND", "REVOKE":
		profile.ExpireSubscription()
		return true, nil

	default:
		return false, nil
	}
}

func applyLifetimeNotification(profile *profiles.UserProfile, notification DecodedNotification, txn DecodedTransaction) (bool, error) {
	switch notification.NotificationType {
	case "ONE_TIME_CHARGE", "REFUND_REVERSED":
		tier, err := TierForProduct(txn.ProductID)
		if err != nil {
			return false, err
		}
		profile.GrantLifetime(tier, txn.OriginalTransactionID, txn.PurchaseDate)
		return true, nil

	case "REFUND", "REVOKE":
		profile.RevokeLifetime()
		return true, nil

	default:
		return false, nil
	}
}

// locateSubscriber returns the user a transaction belongs to, or
// profiles.ErrNotFound. A grant never changes owner, so an existing owner is
// final and the app account token comes last.
func (p *NotificationProcessor) locateSubscriber(ctx context.Context, txn DecodedTransaction) (*profiles.UserProfile, error) {
	if p.primary != nil {
		userID, err := p.primary.owners.Owner(ctx, txn.OriginalTransactionID, entitlements.SourceApple, entitlements.SourceAppleLifetime)
		switch {
		case err == nil:
			return p.primary.users.Get(ctx, userID)
		case !errors.Is(err, entitlements.ErrGrantNotFound):
			return nil, fmt.Errorf("find grant owner: %w", err)
		}
	}
	profile, err := p.profilesByTxn.GetByOriginalTransactionID(ctx, txn.OriginalTransactionID)
	if p.primary == nil || txn.AppAccountToken == "" || !errors.Is(err, profiles.ErrNotFound) {
		return profile, err
	}
	return p.primary.tokens.GetByAppAccountToken(ctx, txn.AppAccountToken)
}

func (p *NotificationProcessor) syncTier(ctx context.Context, profile *profiles.UserProfile) error {
	err := p.auth0.UpdateSubscriptionTier(ctx, profile.UserID, profile.Tier.String())
	if errors.Is(err, profiles.ErrAuth0UserNotFound) {
		// The users row is already written and is the source of truth, so a user
		// deleted from Auth0 out of band must not fail the notification.
		p.logger.WarnContext(ctx, "auth0 user missing for subscription profile")
		return nil
	}
	if err != nil {
		return fmt.Errorf("sync auth0 tier %q: %w", profile.UserID, err)
	}
	return nil
}

// applyToSubscriber is one load-modify-save pass for a notification. Only the
// profile save can report a version conflict, and it runs before any notifier or
// Auth0 side effect, so a conflicting pass leaves nothing to undo.
func (p *NotificationProcessor) applyToSubscriber(ctx context.Context, notification DecodedNotification, txn DecodedTransaction) (bool, error) {
	profile, err := p.locateSubscriber(ctx, txn)
	switch {
	case errors.Is(err, profiles.ErrNotFound):
		profile = nil
	case err != nil:
		return false, fmt.Errorf("locate subscriber: %w", err)
	}
	if p.ledger != nil {
		return p.applyPrimary(ctx, notification, txn, profile)
	}

	// An environment mismatch is swallowed: the notification is still marked
	// processed so Apple does not retry, but the profile is not mutated.
	wasNew := false
	if profile != nil && envAllowed(txn.Environment, p.allowedEnvironments) {
		before := subscriptionevents.SnapshotOf(profile)
		changed, err := applyNotification(profile, notification, txn)
		if err != nil {
			return false, err
		}
		if changed {
			if err := p.profilesByTxn.Save(ctx, profile); err != nil {
				return false, fmt.Errorf("save profile %q: %w", profile.UserID, err)
			}
			p.recordNotification(ctx, notification, txn, profile)
			if p.notifier != nil {
				p.notifier.Changed(ctx, before, subscriptionevents.SnapshotOf(profile), subscriptionevents.SourceAppStore)
			}
			if err := p.syncTier(ctx, profile); err != nil {
				return false, err
			}
			wasNew = true
		}
	}
	if !wasNew {
		p.recordNotification(ctx, notification, txn, profile)
	}
	return wasNew, nil
}
