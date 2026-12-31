package subscriptions

import (
	"context"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

// Option configures Routes and NewNotificationProcessor.
type Option func(*options)

type options struct {
	shadow         *entitlements.Shadow
	primary        *primaryLookup
	ledger         ledgerWriter
	appleActivated func(ctx context.Context, userID string)
}

type grantOwners interface {
	Owner(ctx context.Context, externalID string, sources ...entitlements.Source) (string, error)
}

type userReader interface {
	Get(ctx context.Context, userID string) (*profiles.UserProfile, error)
}

type accountTokenReader interface {
	GetByAppAccountToken(ctx context.Context, token string) (*profiles.UserProfile, error)
}

type primaryLookup struct {
	owners grantOwners
	users  userReader
	tokens accountTokenReader
}

// WithPrimaryLookup makes NotificationProcessor find a subscriber by the owner
// of the transaction's ledger grant, then by the users row's original
// transaction id, then by the transaction's app account token. Without it only
// the users row is searched. It is for primary ledger mode.
func WithPrimaryLookup(owners grantOwners, users userReader, tokens accountTokenReader) Option {
	return func(o *options) { o.primary = &primaryLookup{owners: owners, users: users, tokens: tokens} }
}

// WithShadow mirrors every App Store write into the subscription ledger. A nil
// Shadow leaves the ledger off.
func WithShadow(s *entitlements.Shadow) Option {
	return func(o *options) { o.shadow = s }
}

func applyOptions(opts []Option) options {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	return o
}

type grantMutation = func(*entitlements.Grant) *entitlements.Grant

func ledgerSource(txn DecodedTransaction) entitlements.Source {
	if txn.Type == TransactionTypeNonConsumable {
		return entitlements.SourceAppleLifetime
	}
	return entitlements.SourceApple
}

func signedAt(signed, now time.Time) time.Time {
	if signed.IsZero() {
		return now
	}
	return signed
}

// grantFromTransaction describes a grant the ledger does not hold yet. ok is
// false for an unknown product, whose tier cannot be stated.
func grantFromTransaction(txn DecodedTransaction) (entitlements.Grant, bool) {
	tier, err := TierForProduct(txn.ProductID)
	if err != nil {
		return entitlements.Grant{}, false
	}
	g := entitlements.Grant{
		Tier:      entitlements.Tier(tier.String()),
		ProductID: txn.ProductID,
		InTrial:   txn.IsFreeTrial(),
		HadTrial:  txn.IsFreeTrial(),
	}
	if txn.Type == TransactionTypeNonConsumable {
		purchased := txn.PurchaseDate
		g.BillingInterval, g.PurchasedAt = entitlements.IntervalLifetime, &purchased
		return g, true
	}
	end := txn.ExpiresDate
	g.BillingInterval, g.PeriodEnd = IntervalForProduct(txn.ProductID), &end
	return g, true
}

// resubscribed reports whether txn buys a new period after g lapsed. The stored
// status can still say active or grace then, but a renewal starts no later than
// the end of the period it follows.
func resubscribed(g *entitlements.Grant, txn DecodedTransaction) bool {
	if g.PeriodEnd == nil || !txn.ExpiresDate.After(*g.PeriodEnd) {
		return false
	}
	lapse := *g.PeriodEnd
	if g.Status == entitlements.StatusGrace && g.GraceUntil != nil {
		lapse = *g.GraceUntil
	}
	return ended(g) || txn.PurchaseDate.After(lapse)
}

// activate replaces the grant's window with the transaction's. A lifetime grant
// never renews. Otherwise a nil autoRenew keeps the stored value, or gives true
// for a new grant or a re-subscribe.
func activate(txn DecodedTransaction, autoRenew *bool) grantMutation {
	return func(existing *entitlements.Grant) *entitlements.Grant {
		g, ok := grantFromTransaction(txn)
		if !ok {
			return nil
		}
		g.Status = entitlements.StatusActive
		lifetime := txn.Type == TransactionTypeNonConsumable
		g.AutoRenew = !lifetime
		if existing != nil {
			g.AutoRenew = !lifetime && (existing.AutoRenew || resubscribed(existing, txn))
			g.HadTrial = g.HadTrial || existing.HadTrial
		}
		if autoRenew != nil && !lifetime {
			g.AutoRenew = *autoRenew
		}
		return &g
	}
}

// statusChange applies change to the stored grant, or to one built from the
// transaction. change returns false to leave the ledger as it is.
func statusChange(txn DecodedTransaction, change func(g *entitlements.Grant, isNew bool) bool) grantMutation {
	return func(existing *entitlements.Grant) *entitlements.Grant {
		if existing != nil {
			if !change(existing, false) {
				return nil
			}
			return existing
		}
		g, ok := grantFromTransaction(txn)
		if !ok || !change(&g, true) {
			return nil
		}
		return &g
	}
}

func ended(g *entitlements.Grant) bool {
	return g.Status == entitlements.StatusExpired || g.Status == entitlements.StatusRevoked
}

func expire(txn DecodedTransaction) grantMutation {
	return statusChange(txn, func(g *entitlements.Grant, _ bool) bool {
		if g.Status == entitlements.StatusRevoked {
			return false
		}
		g.Status, g.GraceUntil, g.InTrial = entitlements.StatusExpired, nil, false
		return true
	})
}

func revoke(txn DecodedTransaction, reason entitlements.RevokeReason) grantMutation {
	return statusChange(txn, func(g *entitlements.Grant, _ bool) bool {
		g.Status, g.RevokeReason = entitlements.StatusRevoked, reason
		g.AutoRenew, g.GraceUntil, g.InTrial = false, nil, false
		return true
	})
}

func enterGrace(txn DecodedTransaction, autoRenew *bool, until time.Time) grantMutation {
	return statusChange(txn, func(g *entitlements.Grant, isNew bool) bool {
		if ended(g) {
			return false
		}
		if isNew {
			g.AutoRenew = autoRenew == nil || *autoRenew
		}
		g.Status, g.GraceUntil = entitlements.StatusGrace, &until
		return true
	})
}

func renewalStatus(n DecodedNotification) (enabled, ok bool) {
	switch {
	case n.AutoRenew != nil:
		return *n.AutoRenew, true
	case n.Subtype == "AUTO_RENEW_ENABLED":
		return true, true
	case n.Subtype == "AUTO_RENEW_DISABLED":
		return false, true
	default:
		return false, false
	}
}

func setAutoRenew(txn DecodedTransaction, enabled bool, at time.Time) grantMutation {
	return statusChange(txn, func(g *entitlements.Grant, isNew bool) bool {
		if isNew {
			g.Status = entitlements.StatusExpired
			if txn.ExpiresDate.After(at) {
				g.Status = entitlements.StatusActive
			}
		}
		g.AutoRenew = enabled && g.Status != entitlements.StatusRevoked
		return true
	})
}

// notificationMutation is the change a notification makes to its grant, or nil
// when the notification is only audited.
func notificationMutation(n DecodedNotification, txn DecodedTransaction, at time.Time) grantMutation {
	if txn.Type == TransactionTypeNonConsumable {
		switch n.NotificationType {
		case "ONE_TIME_CHARGE", "REFUND_REVERSED":
			return activate(txn, nil)
		case "REFUND":
			return revoke(txn, entitlements.RevokeRefund)
		case "REVOKE":
			return revoke(txn, entitlements.RevokeRevoke)
		default:
			return nil
		}
	}

	switch n.NotificationType {
	case "SUBSCRIBED", "OFFER_REDEEMED", "DID_RENEW":
		return activate(txn, n.AutoRenew)
	case "DID_CHANGE_RENEWAL_PREF":
		if n.Subtype == "UPGRADE" {
			return activate(txn, n.AutoRenew)
		}
		return nil
	case "DID_CHANGE_RENEWAL_STATUS":
		if enabled, ok := renewalStatus(n); ok {
			return setAutoRenew(txn, enabled, at)
		}
		return nil
	case "DID_FAIL_TO_RENEW":
		if entersGrace(n) {
			return enterGrace(txn, n.AutoRenew, graceEnd(n, txn))
		}
		return expire(txn)
	case "EXPIRED", "GRACE_PERIOD_EXPIRED":
		return expire(txn)
	case "REFUND":
		return revoke(txn, entitlements.RevokeRefund)
	case "REVOKE":
		return revoke(txn, entitlements.RevokeRevoke)
	default:
		return nil
	}
}

// recordNotification writes the notification to the ledger. found is the
// profile the users row lookup returned, or nil.
func notificationEvent(n DecodedNotification) entitlements.Event {
	return entitlements.Event{
		Source:          entitlements.EventSourceApple,
		ExternalEventID: n.NotificationUUID,
		EventType:       n.NotificationType,
	}
}

func (p *NotificationProcessor) recordNotification(ctx context.Context, n DecodedNotification, txn DecodedTransaction, found *profiles.UserProfile) {
	if p.shadow == nil {
		return
	}
	event := notificationEvent(n)
	userID, ok := p.shadow.Owner(ctx, txn.OriginalTransactionID, entitlements.SourceApple, entitlements.SourceAppleLifetime)
	if !ok && found != nil {
		userID = found.UserID
	}
	allowed := envAllowed(txn.Environment, p.allowedEnvironments)
	if userID == "" {
		event.GrantExternalID, event.Outcome = txn.OriginalTransactionID, entitlements.OutcomeNoUser
		if !allowed {
			event.Outcome = entitlements.OutcomeRejected
		}
		p.shadow.Record(ctx, event)
		return
	}
	at := signedAt(n.SignedDate, p.now())
	change := entitlements.Change{
		Source:     ledgerSource(txn),
		ExternalID: txn.OriginalTransactionID,
		EventAt:    at,
		Reject:     !allowed,
		Event:      event,
	}
	if allowed {
		change.Mutate = notificationMutation(n, txn, at)
	}
	p.shadow.Apply(ctx, userID, change)
}

func verifyMutation(txn DecodedTransaction, now time.Time) grantMutation {
	switch {
	case !txn.RevocationDate.IsZero():
		return revoke(txn, entitlements.RevokeRefund)
	case txn.Type == TransactionTypeNonConsumable || txn.ExpiresDate.After(now):
		return activate(txn, nil)
	default:
		return statusChange(txn, func(g *entitlements.Grant, _ bool) bool {
			g.HadTrial = g.HadTrial || txn.IsFreeTrial()
			if g.Status == entitlements.StatusGrace && g.GraceUntil != nil && g.GraceUntil.After(now) {
				return true
			}
			g.Status, g.GraceUntil, g.InTrial = entitlements.StatusExpired, nil, false
			return true
		})
	}
}

func newer(a, b DecodedTransaction) bool {
	if !a.PurchaseDate.Equal(b.PurchaseDate) {
		return a.PurchaseDate.After(b.PurchaseDate)
	}
	return a.ExpiresDate.After(b.ExpiresDate)
}

// verifyChanges is one change per original transaction id, taken from its
// latest purchase. Unknown products are left out.
func verifyChanges(txns []DecodedTransaction, now time.Time) []entitlements.Change {
	latest := make(map[string]DecodedTransaction, len(txns))
	var order []string
	for _, txn := range txns {
		current, seen := latest[txn.OriginalTransactionID]
		if !seen {
			order = append(order, txn.OriginalTransactionID)
		}
		if !seen || newer(txn, current) {
			latest[txn.OriginalTransactionID] = txn
		}
	}
	var changes []entitlements.Change
	for _, id := range order {
		txn := latest[id]
		if _, ok := grantFromTransaction(txn); !ok {
			continue
		}
		changes = append(changes, entitlements.Change{
			Source:     ledgerSource(txn),
			ExternalID: id,
			EventAt:    signedAt(txn.SignedDate, now),
			Mutate:     verifyMutation(txn, now),
			Event:      entitlements.Event{Source: entitlements.EventSourceApple, EventType: "verify"},
		})
	}
	return changes
}
