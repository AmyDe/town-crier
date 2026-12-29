package playbilling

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

const (
	eventNoUser     = "no_user"
	eventRejected   = "unknown_product"
	eventLinkExpire = "linked_replaced"
)

// Origin names what caused a purchase to be applied, for the audit trail.
type Origin struct {
	Source    entitlements.EventSource
	EventType string
	// Revoked is set when Google said the purchase was taken back: an expired
	// subscription or a cancelled lifetime then records this reason.
	Revoked entitlements.RevokeReason
}

// State is what a purchase gives now.
type State string

// State values as they appear in the verify response. StateClaimed is used by
// the response alone, for a purchase held by another account.
const (
	StateActive   State = "active"
	StatePending  State = "pending"
	StateInactive State = "inactive"
	StateClaimed  State = "claimed"
)

// Rejection says why a purchase was not applied.
type Rejection string

// Rejection values.
const (
	// RejectionMissing: Google does not know the token.
	RejectionMissing Rejection = "missing"
	// RejectionRefused: Google refused the request for the token.
	RejectionRefused        Rejection = "refused"
	RejectionTestPurchase   Rejection = "test_purchase"
	RejectionUnknownProduct Rejection = "unknown_product"
)

// Applied reports what applying Google's state did.
type Applied struct {
	// UserID is the purchase's owner, empty when it was rejected or nobody
	// could be named.
	UserID    string
	Outcome   entitlements.Outcome
	State     State
	Rejection Rejection
	// Acknowledged is whether Google holds an acknowledgement;
	// AcknowledgedNow that this call sent it; AckFailed that it must be retried.
	Acknowledged    bool
	AcknowledgedNow bool
	AckFailed       bool

	settle bool
}

func rejected(why Rejection) Applied {
	return Applied{Outcome: entitlements.OutcomeRejected, State: StateInactive, Rejection: why}
}

// ApplySubscription fetches the subscription purchase, writes its current state
// to the ledger for its owner, acknowledges it and settles any overlap.
// callerUserID is the signed-in user, or empty when there is none. It is safe
// to repeat; an error means the caller should retry, and matches
// ErrUnavailable when Google was at fault.
func (s *Service) ApplySubscription(ctx context.Context, token string, origin Origin, callerUserID string) (Applied, error) {
	a, err := s.applySubscription(ctx, token, origin, callerUserID, true)
	return s.settled(ctx, a, err)
}

// ApplyLifetime is ApplySubscription for the one-time lifetime product.
func (s *Service) ApplyLifetime(ctx context.Context, token string, origin Origin, callerUserID string) (Applied, error) {
	a, err := s.applyLifetime(ctx, token, origin, callerUserID)
	return s.settled(ctx, a, err)
}

func (s *Service) settled(ctx context.Context, a Applied, err error) (Applied, error) {
	if err == nil && a.settle {
		s.settleDetached(ctx, a.UserID)
	}
	return a, err
}

func (s *Service) fetchRejection(err error) (Applied, error) {
	switch {
	case errors.Is(err, ErrMissing):
		return rejected(RejectionMissing), nil
	case errors.Is(err, ErrRejected):
		return rejected(RejectionRefused), nil
	default:
		return Applied{}, err
	}
}

// purchase is one fetched purchase ready to be written.
type purchase struct {
	source      entitlements.Source
	token       string
	linkedToken string
	fetchedAt   time.Time
	origin      Origin
	mutate      func(*entitlements.Grant) *entitlements.Grant
	// ackPending is Google's flag; purchased says the money was taken.
	ackPending, purchased bool
	acknowledge           func(context.Context) error
}

func (s *Service) applySubscription(ctx context.Context, token string, origin Origin, callerUserID string, followLinked bool) (Applied, error) {
	// Stamped before the fetch, so of two concurrent applies the one that saw
	// newer state wins.
	fetchedAt := s.now()
	sub, err := s.play.Subscription(ctx, token)
	if err != nil {
		return s.fetchRejection(err)
	}
	if sub.Test && !s.cfg.AllowTestPurchases {
		return rejected(RejectionTestPurchase), nil
	}
	hints := ownerHints{
		token: token, accountID: sub.AccountID, linkedToken: sub.LinkedToken,
		expiredAccountID: sub.ExpiredAccountID, expiredToken: sub.ExpiredToken,
	}
	switch sub.State {
	case statePurchaseCanceled:
		if followLinked && sub.LinkedToken != "" {
			if _, err := s.applySubscription(ctx, sub.LinkedToken, origin, callerUserID, false); err != nil {
				return Applied{}, err
			}
		}
		return s.ignore(ctx, hints, origin, callerUserID, StateInactive)
	case statePending, stateActive, stateGrace, stateOnHold, statePaused, stateCanceled, stateExpired:
	default:
		s.logger.ErrorContext(ctx, "unknown play subscription state", "state", sub.State)
		return Applied{}, fmt.Errorf("unknown subscription state %q: %w", sub.State, ErrUnavailable)
	}

	item, pl, ok := entitledItem(sub.Items)
	if !ok {
		return s.unknownProduct(ctx, token, origin)
	}
	if sub.State == statePending {
		return s.ignore(ctx, hints, origin, callerUserID, StatePending)
	}
	ahead := item.ExpiryTime.After(fetchedAt)
	if item.ExpiryTime.IsZero() && (sub.State == stateActive || sub.State == stateGrace || sub.State == stateCanceled) {
		return Applied{}, fmt.Errorf("subscription in state %q has no expiry: %w", sub.State, ErrUnavailable)
	}
	return s.attribute(ctx, hints, origin, callerUserID, purchase{
		source:      entitlements.SourceGoogle,
		token:       token,
		linkedToken: sub.LinkedToken,
		fetchedAt:   fetchedAt,
		origin:      origin,
		mutate:      subscriptionMutation(sub, item, pl, fetchedAt, origin.Revoked),
		ackPending:  sub.AckPending,
		purchased: sub.State == stateActive || sub.State == stateGrace || sub.State == stateOnHold ||
			sub.State == statePaused || (sub.State == stateCanceled && ahead),
		acknowledge: func(ctx context.Context) error {
			return s.play.AcknowledgeSubscription(ctx, item.ProductID, token)
		},
	})
}

func (s *Service) applyLifetime(ctx context.Context, token string, origin Origin, callerUserID string) (Applied, error) {
	fetchedAt := s.now()
	p, err := s.play.Product(ctx, token)
	if err != nil {
		return s.fetchRejection(err)
	}
	if p.Test && !s.cfg.AllowTestPurchases {
		return rejected(RejectionTestPurchase), nil
	}
	switch p.State {
	case purchasePurchased, purchaseCancelled, purchasePending:
	default:
		s.logger.ErrorContext(ctx, "unknown play purchase state", "state", p.State)
		return Applied{}, fmt.Errorf("unknown purchase state %q: %w", p.State, ErrUnavailable)
	}
	if !slices.Contains(p.ProductIDs, ProductLifetime) {
		return s.unknownProduct(ctx, token, origin)
	}
	hints := ownerHints{token: token, accountID: p.AccountID}
	if p.State == purchasePending {
		return s.ignore(ctx, hints, origin, callerUserID, StatePending)
	}
	return s.attribute(ctx, hints, origin, callerUserID, purchase{
		source:     entitlements.SourceGoogleLifetime,
		token:      token,
		fetchedAt:  fetchedAt,
		origin:     origin,
		mutate:     lifetimeMutation(p, origin.Revoked),
		ackPending: p.AckPending,
		purchased:  p.State == purchasePurchased,
		// Never consume: that would let the user buy it again.
		acknowledge: func(ctx context.Context) error {
			return s.play.AcknowledgeProduct(ctx, ProductLifetime, token)
		},
	})
}

// ignore records that a purchase with nothing to grant was seen.
func (s *Service) ignore(ctx context.Context, hints ownerHints, origin Origin, callerUserID string, state State) (Applied, error) {
	profile, err := s.owner(ctx, hints, callerUserID)
	if err != nil {
		return Applied{}, err
	}
	if profile == nil {
		return s.noOwner(ctx, hints.token, origin)
	}
	_, err = s.ledger.Note(ctx, profile.UserID, entitlements.Event{
		Source:          origin.Source,
		EventType:       origin.EventType,
		GrantExternalID: hints.token,
		Outcome:         entitlements.OutcomeIgnored,
	})
	if errors.Is(err, entitlements.ErrUserNotFound) {
		return s.noOwner(ctx, hints.token, origin)
	}
	if err != nil {
		return Applied{}, fmt.Errorf("record ignored purchase: %w", err)
	}
	return Applied{UserID: profile.UserID, Outcome: entitlements.OutcomeIgnored, State: state}, nil
}

// noOwner leaves the purchase unacknowledged, so that Google refunds it if
// nobody claims it.
func (s *Service) noOwner(ctx context.Context, token string, origin Origin) (Applied, error) {
	err := s.alertOnce(ctx, token, origin, eventNoUser, entitlements.OutcomeNoUser, subscriptionevents.AlertNoUser)
	if err != nil {
		return Applied{}, err
	}
	return Applied{Outcome: entitlements.OutcomeNoUser, State: StateInactive}, nil
}

func (s *Service) unknownProduct(ctx context.Context, token string, origin Origin) (Applied, error) {
	err := s.alertOnce(ctx, token, origin, eventRejected, entitlements.OutcomeRejected, subscriptionevents.AlertRejected)
	if err != nil {
		return Applied{}, err
	}
	return rejected(RejectionUnknownProduct), nil
}

// alertOnce records a purchase that nobody's ledger holds and alerts the first
// time for its token.
func (s *Service) alertOnce(ctx context.Context, token string, origin Origin, reason string, outcome entitlements.Outcome, kind subscriptionevents.AlertKind) error {
	recorded, err := s.ledger.Record(ctx, entitlements.Event{
		Source:          entitlements.EventSourceGoogle,
		EventType:       origin.EventType,
		GrantExternalID: token,
		ExternalEventID: token + ":" + reason,
		Outcome:         outcome,
	})
	if err != nil {
		return fmt.Errorf("record %s purchase: %w", reason, err)
	}
	if recorded != entitlements.OutcomeDuplicate {
		s.alert(ctx, kind)
	}
	return nil
}

// attribute finds the owner and commits the purchase for them. The second
// attempt covers another account claiming the token between the two steps.
func (s *Service) attribute(ctx context.Context, hints ownerHints, origin Origin, callerUserID string, p purchase) (Applied, error) {
	for attempt := 0; ; attempt++ {
		profile, err := s.owner(ctx, hints, callerUserID)
		if err != nil {
			return Applied{}, err
		}
		if profile == nil {
			return s.noOwner(ctx, p.token, origin)
		}
		out, err := s.commit(ctx, profile, p)
		switch {
		case errors.Is(err, entitlements.ErrGrantOwnedByOther) && attempt == 0:
			continue
		case errors.Is(err, entitlements.ErrUserNotFound):
			return s.noOwner(ctx, p.token, origin)
		default:
			return out, err
		}
	}
}

func (s *Service) commit(ctx context.Context, profile *profiles.UserProfile, p purchase) (Applied, error) {
	res, err := s.write(ctx, profile, func(_ entitlements.Cache, grants []entitlements.Grant) ([]entitlements.Change, error) {
		changes := []entitlements.Change{{
			Source:     p.source,
			ExternalID: p.token,
			EventAt:    p.fetchedAt,
			MustOwn:    true,
			Mutate:     p.mutate,
			Event:      entitlements.Event{Source: p.origin.Source, EventType: p.origin.EventType},
		}}
		if old, ok := s.replaced(grants, p); ok {
			changes = append(changes, expire(old, p))
		}
		return changes, nil
	})
	if err != nil {
		return Applied{}, err
	}
	stored, found := find(res.Grants, p.source, p.token)
	access := found && stored.GivesAccessAt(s.now())
	if access && p.linkedToken != "" {
		if err := s.expireForOtherOwner(ctx, profile.UserID, p); err != nil {
			return Applied{}, err
		}
	}

	out := Applied{UserID: profile.UserID, Outcome: entitlements.OutcomeApplied, State: StateInactive, settle: access}
	if len(res.Outcomes) > 0 {
		out.Outcome = res.Outcomes[0]
	}
	if access {
		out.State = StateActive
	}
	out.Acknowledged = !p.ackPending
	if p.ackPending && p.purchased && found && stored.Status != entitlements.StatusRevoked {
		if err := p.acknowledge(ctx); err != nil {
			s.logger.ErrorContext(ctx, "acknowledge play purchase", "error", err)
			out.AckFailed = true
		} else {
			out.Acknowledged, out.AcknowledgedNow = true, true
		}
	}
	return out, nil
}

// replaced returns the owner's grant for the token this purchase replaces, only
// when the new purchase gives access: a pending upgrade must not end the plan
// still in use.
func (s *Service) replaced(grants []entitlements.Grant, p purchase) (entitlements.Grant, bool) {
	if p.linkedToken == "" || p.linkedToken == p.token {
		return entitlements.Grant{}, false
	}
	var existing *entitlements.Grant
	if g, ok := find(grants, p.source, p.token); ok {
		if g.LastEventAt.After(p.fetchedAt) {
			return entitlements.Grant{}, false
		}
		existing = &g
	}
	next := p.mutate(existing)
	if next == nil {
		return entitlements.Grant{}, false
	}
	next.Source = p.source
	if !next.GivesAccessAt(s.now()) {
		return entitlements.Grant{}, false
	}
	old, ok := find(grants, entitlements.SourceGoogle, p.linkedToken)
	return old, ok && old.Status != entitlements.StatusRevoked
}

func (s *Service) expireForOtherOwner(ctx context.Context, buyerID string, p purchase) error {
	if p.linkedToken == p.token {
		return nil
	}
	oldID, err := s.holderID(ctx, p.linkedToken)
	if err != nil || oldID == "" || oldID == buyerID {
		return err
	}
	profile, err := s.profile(ctx, oldID)
	if err != nil || profile == nil {
		return err
	}
	_, err = s.write(ctx, profile, func(_ entitlements.Cache, grants []entitlements.Grant) ([]entitlements.Change, error) {
		old, ok := find(grants, entitlements.SourceGoogle, p.linkedToken)
		if !ok || old.Status == entitlements.StatusRevoked {
			return nil, nil
		}
		return []entitlements.Change{expire(old, p)}, nil
	})
	return err
}

func expire(old entitlements.Grant, p purchase) entitlements.Change {
	return entitlements.Change{
		Source:     entitlements.SourceGoogle,
		ExternalID: old.ExternalID,
		EventAt:    p.fetchedAt,
		Mutate: func(existing *entitlements.Grant) *entitlements.Grant {
			if existing == nil || existing.Status == entitlements.StatusRevoked {
				return nil
			}
			g := *existing
			g.Status, g.AutoRenew, g.InTrial, g.GraceUntil = entitlements.StatusExpired, false, false, nil
			return &g
		},
		Event: entitlements.Event{Source: p.origin.Source, EventType: eventLinkExpire},
	}
}

func find(grants []entitlements.Grant, source entitlements.Source, externalID string) (entitlements.Grant, bool) {
	i := slices.IndexFunc(grants, func(g entitlements.Grant) bool {
		return g.Source == source && g.ExternalID == externalID
	})
	if i < 0 {
		return entitlements.Grant{}, false
	}
	return grants[i], true
}

// write applies the built changes and then tells the owner and Auth0. Auth0 is
// synced even when nothing changed, because a retry can follow a sync that
// failed after the write committed.
func (s *Service) write(ctx context.Context, profile *profiles.UserProfile, build entitlements.Builder) (entitlements.WriteResult, error) {
	res, err := s.ledger.Write(ctx, profile.UserID, build)
	if err != nil {
		return res, fmt.Errorf("write subscription ledger: %w", err)
	}
	before, after := *profile, *profile
	before.ApplyLedger(res.Before)
	after.ApplyLedger(res.After)
	s.notify.Changed(ctx, subscriptionevents.SnapshotOf(&before), subscriptionevents.SnapshotOf(&after), subscriptionevents.SourceGooglePlay)

	err = s.auth0.UpdateSubscriptionTier(ctx, profile.UserID, after.Tier.String())
	if errors.Is(err, profiles.ErrAuth0UserNotFound) {
		s.logger.WarnContext(ctx, "auth0 user missing for subscription profile")
		return res, nil
	}
	if err != nil {
		return res, fmt.Errorf("sync auth0 tier: %w", err)
	}
	return res, nil
}
