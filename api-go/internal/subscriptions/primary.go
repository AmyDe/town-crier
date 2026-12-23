package subscriptions

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

type ledgerWriter interface {
	Write(ctx context.Context, userID string, build entitlements.Builder) (entitlements.WriteResult, error)
	Record(ctx context.Context, e entitlements.Event) (entitlements.Outcome, error)
}

// WithLedger is primary ledger mode: notifications and verify write only
// through the ledger, which derives the users row, and a ledger failure fails
// the request. Use it with WithPrimaryLookup.
func WithLedger(l ledgerWriter) Option {
	return func(o *options) { o.ledger = l }
}

// WithAppleActivationHook is called, in primary ledger mode, after a committed
// write that leaves an Apple subscription or lifetime grant it touched active.
// It may be called again for a retried event.
func WithAppleActivationHook(hook func(ctx context.Context, userID string)) Option {
	return func(o *options) { o.appleActivated = hook }
}

// snapshots returns the stored subscription state around a ledger write and the
// profile as written.
func snapshots(profile *profiles.UserProfile, res entitlements.WriteResult) (before, after subscriptionevents.Snapshot, written *profiles.UserProfile) {
	old, current := *profile, *profile
	old.ApplyLedger(res.Before)
	current.ApplyLedger(res.After)
	return subscriptionevents.SnapshotOf(&old), subscriptionevents.SnapshotOf(&current), &current
}

func appleActive(changes []entitlements.Change, grants []entitlements.Grant) bool {
	for _, c := range changes {
		if c.Source != entitlements.SourceApple && c.Source != entitlements.SourceAppleLifetime {
			continue
		}
		for _, g := range grants {
			if g.Source == c.Source && g.ExternalID == c.ExternalID && g.Status == entitlements.StatusActive {
				return true
			}
		}
	}
	return false
}

// activates reports whether a notification needs its product's tier, so that an
// unknown product fails it.
func activates(n DecodedNotification, txn DecodedTransaction) bool {
	if txn.Type == TransactionTypeNonConsumable {
		return n.NotificationType == "ONE_TIME_CHARGE" || n.NotificationType == "REFUND_REVERSED"
	}
	switch n.NotificationType {
	case "SUBSCRIBED", "OFFER_REDEEMED", "DID_RENEW":
		return true
	default:
		return n.NotificationType == "DID_CHANGE_RENEWAL_PREF" && n.Subtype == "UPGRADE"
	}
}

// applyPrimary is applyToSubscriber for primary ledger mode. The tier sync runs
// even when the ledger already holds the notification, because a retry follows
// a sync that failed after the write committed.
func (p *NotificationProcessor) applyPrimary(ctx context.Context, n DecodedNotification, txn DecodedTransaction, profile *profiles.UserProfile) (bool, error) {
	event := entitlements.Event{
		Source:          entitlements.EventSourceApple,
		ExternalEventID: n.NotificationUUID,
		EventType:       n.NotificationType,
	}
	allowed := envAllowed(txn.Environment, p.allowedEnvironments)
	if profile == nil || !allowed {
		outcome := entitlements.OutcomeNoUser
		if !allowed {
			outcome = entitlements.OutcomeRejected
		}
		return false, p.recordUnapplied(ctx, event, txn, outcome)
	}
	if activates(n, txn) {
		if _, err := TierForProduct(txn.ProductID); err != nil {
			return false, err
		}
	}

	at := signedAt(n.SignedDate, p.now())
	change := entitlements.Change{
		Source:     ledgerSource(txn),
		ExternalID: txn.OriginalTransactionID,
		EventAt:    at,
		Mutate:     notificationMutation(n, txn, at),
		Event:      event,
	}
	res, err := p.ledger.Write(ctx, profile.UserID, func(entitlements.Cache, []entitlements.Grant) ([]entitlements.Change, error) {
		return []entitlements.Change{change}, nil
	})
	if errors.Is(err, entitlements.ErrTransactionClaimed) {
		p.logger.WarnContext(ctx, "notification transaction belongs to another profile", "notificationType", n.NotificationType)
		return false, p.recordUnapplied(ctx, event, txn, entitlements.OutcomeRejected)
	}
	if err != nil {
		return false, fmt.Errorf("write subscription ledger: %w", err)
	}

	before, after, written := snapshots(profile, res)
	if p.notifier != nil {
		p.notifier.Changed(ctx, before, after, subscriptionevents.SourceAppStore)
	}
	if change.Mutate != nil || before.Tier != after.Tier {
		if err := p.syncTier(ctx, written); err != nil {
			return false, err
		}
	}
	if p.appleActivated != nil && appleActive([]entitlements.Change{change}, res.Grants) {
		p.appleActivated(ctx, profile.UserID)
	}
	return change.Mutate != nil && len(res.Outcomes) == 1 && res.Outcomes[0] == entitlements.OutcomeApplied, nil
}

func (p *NotificationProcessor) recordUnapplied(ctx context.Context, event entitlements.Event, txn DecodedTransaction, outcome entitlements.Outcome) error {
	event.GrantExternalID, event.Outcome = txn.OriginalTransactionID, outcome
	if _, err := p.ledger.Record(ctx, event); err != nil {
		return fmt.Errorf("record subscription event: %w", err)
	}
	return nil
}

// verifyPrimary is the write half of verifyOnce for primary ledger mode.
func (h *handler) verifyPrimary(ctx context.Context, profile *profiles.UserProfile, accepted []DecodedTransaction, now time.Time) (*profiles.UserProfile, error) {
	// A transaction another users row holds is refused when it would give
	// access and otherwise left out, so it can never become this user's grant.
	grantsAccess := map[string]bool{}
	foreign := map[string]bool{}
	for _, txn := range accepted {
		id := txn.OriginalTransactionID
		live := txn.RevocationDate.IsZero() && (txn.Type == TransactionTypeNonConsumable || txn.ExpiresDate.After(now))
		grantsAccess[id] = grantsAccess[id] || live
		err := h.requireOwnedBy(ctx, profile.UserID, id)
		var conflict *conflictError
		switch {
		case errors.As(err, &conflict) && !live:
			foreign[id] = true
		case err != nil:
			return nil, err
		}
	}
	changes := verifyChanges(slices.DeleteFunc(slices.Clone(accepted), func(t DecodedTransaction) bool {
		return foreign[t.OriginalTransactionID]
	}), now)
	for i := range changes {
		changes[i].MustOwn = grantsAccess[changes[i].ExternalID]
	}

	res, err := h.ledger.Write(ctx, profile.UserID, func(entitlements.Cache, []entitlements.Grant) ([]entitlements.Change, error) {
		return changes, nil
	})
	switch {
	case errors.Is(err, entitlements.ErrTransactionClaimed), errors.Is(err, entitlements.ErrGrantOwnedByOther):
		return nil, &conflictError{}
	case errors.Is(err, entitlements.ErrUserNotFound):
		return nil, &userNotFoundError{userID: profile.UserID}
	case err != nil:
		return nil, fmt.Errorf("write subscription ledger: %w", err)
	}

	before, after, written := snapshots(profile, res)
	if h.notifier != nil {
		h.notifier.Changed(ctx, before, after, subscriptionevents.SourceAppStore)
	}
	if h.processor.appleActivated != nil && appleActive(changes, res.Grants) {
		h.processor.appleActivated(ctx, profile.UserID)
	}
	return written, nil
}
