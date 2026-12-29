package playbilling

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

const (
	reconcileWindow = 48 * time.Hour
	// maxVoidedPages bounds a list that never ends.
	maxVoidedPages = 100
)

const (
	eventReconcile      = "reconcile"
	eventVoided         = "voided_purchase"
	eventChargeback     = "voided_chargeback"
	eventUnacknowledged = "unacknowledged_refund"
	eventLookupMissing  = "lookup_missing"
)

var (
	errLookupRefused = errors.New("google refused the purchase lookup")
	errReconcile     = errors.New("playbilling: some purchases failed to reconcile")
)

// tally counts what one Reconcile run did.
type tally struct{ checked, failed, acknowledged int }

// Reconcile applies Google's state to every Play grant that is due, retrying
// acknowledgement; applies the voided purchases list; and settles users who pay
// twice. It never removes access because a lookup failed. One failure does not
// stop the rest; err reports that some failed.
func (s *Service) Reconcile(ctx context.Context) (checked, failed, acknowledged int, err error) {
	var t tally
	for _, step := range []func(context.Context, *tally) error{s.reconcileDue, s.reconcileVoided, s.reconcileOverlaps} {
		if ctx.Err() == nil {
			if err := step(ctx, &t); err != nil && ctx.Err() == nil {
				s.fail(ctx, &t, "reconcile play step", err)
			}
		}
	}
	switch {
	case ctx.Err() != nil:
		err = ctx.Err()
	case t.failed > 0:
		err = errReconcile
	}
	return t.checked, t.failed, t.acknowledged, err
}

func (s *Service) fail(ctx context.Context, t *tally, message string, err error) {
	t.failed++
	s.logger.ErrorContext(ctx, message, "error", err)
}

func (s *Service) reconcileDue(ctx context.Context, t *tally) error {
	due, err := s.ledger.GoogleDueForReconcile(ctx, reconcileWindow)
	if err != nil {
		return fmt.Errorf("list due grants: %w", err)
	}
	for _, g := range due {
		if ctx.Err() != nil {
			return nil
		}
		t.checked++
		if err := s.reconcileGrant(ctx, t, g, Origin{Source: entitlements.EventSourceReconcile, EventType: eventReconcile}); err != nil {
			s.fail(ctx, t, "reconcile play purchase", err)
		}
	}
	return nil
}

func (s *Service) reconcileGrant(ctx context.Context, t *tally, g entitlements.Grant, origin Origin) error {
	apply := s.ApplySubscription
	if g.Source == entitlements.SourceGoogleLifetime {
		apply = s.ApplyLifetime
	}
	applied, err := apply(ctx, g.ExternalID, origin, "")
	if err != nil {
		return err
	}
	if applied.AcknowledgedNow {
		t.acknowledged++
	}
	switch {
	case applied.AckFailed:
		return errAcknowledgeFailed
	case applied.Rejection == RejectionMissing:
		return s.unknownAtGoogle(ctx, g)
	case applied.Rejection == RejectionRefused:
		return errLookupRefused
	}
	return nil
}

// unknownAtGoogle handles a grant whose token Google no longer knows. One that
// gives no access stops claiming to renew, which takes it out of the due list.
// One that does is left alone for the owner to look at.
func (s *Service) unknownAtGoogle(ctx context.Context, g entitlements.Grant) error {
	current, ok, err := s.stored(ctx, g.UserID, g.ExternalID)
	if err != nil || !ok || current.Status == entitlements.StatusRevoked {
		return err
	}
	if current.GivesAccessAt(s.now()) {
		return s.noteOnce(ctx, g.UserID, current.ExternalID, eventLookupMissing, entitlements.OutcomeRejected, subscriptionevents.AlertRejected)
	}
	profile, err := s.profile(ctx, g.UserID)
	if err != nil || profile == nil {
		return err
	}
	at := s.now()
	_, err = s.write(ctx, profile, func(_ entitlements.Cache, grants []entitlements.Grant) ([]entitlements.Change, error) {
		old, ok := find(grants, current.Source, current.ExternalID)
		if !ok || old.Status == entitlements.StatusRevoked || old.GivesAccessAt(at) {
			return nil, nil
		}
		return []entitlements.Change{change(old, at, eventLookupMissing, func(g *entitlements.Grant) {
			g.Status, g.AutoRenew, g.InTrial, g.GraceUntil = entitlements.StatusExpired, false, false, nil
		})}, nil
	})
	return err
}

// change edits a stored grant without making a later message from Google look
// stale.
func change(old entitlements.Grant, at time.Time, eventType string, edit func(*entitlements.Grant)) entitlements.Change {
	return entitlements.Change{
		Source:          old.Source,
		ExternalID:      old.ExternalID,
		EventAt:         at,
		KeepLastEventAt: true,
		Mutate: func(existing *entitlements.Grant) *entitlements.Grant {
			if existing == nil {
				return nil
			}
			g := *existing
			edit(&g)
			return &g
		},
		Event: entitlements.Event{Source: entitlements.EventSourceReconcile, EventType: eventType},
	}
}

// stored returns the user's Google Play grant for token.
func (s *Service) stored(ctx context.Context, userID, token string) (entitlements.Grant, bool, error) {
	grants, err := s.ledger.Grants(ctx, userID)
	if err != nil {
		return entitlements.Grant{}, false, fmt.Errorf("list grants: %w", err)
	}
	g, ok := find(grants, entitlements.SourceGoogle, token)
	if !ok {
		g, ok = find(grants, entitlements.SourceGoogleLifetime, token)
	}
	return g, ok, nil
}

// noteOnce records something about the user's purchase and alerts the first time
// for its token.
func (s *Service) noteOnce(ctx context.Context, userID, token, eventType string, outcome entitlements.Outcome, kind subscriptionevents.AlertKind) error {
	recorded, err := s.ledger.Note(ctx, userID, entitlements.Event{
		Source:          entitlements.EventSourceReconcile,
		EventType:       eventType,
		GrantExternalID: token,
		ExternalEventID: token + ":" + eventType,
		Outcome:         outcome,
	})
	if errors.Is(err, entitlements.ErrUserNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("record %s: %w", eventType, err)
	}
	if recorded != entitlements.OutcomeDuplicate {
		s.alert(ctx, kind)
	}
	return nil
}

// voided is what the list says about one token, across all its orders.
type voided struct {
	token                         string
	chargeback, unacknowledgedged bool
}

// Google's voidedReason values.
const (
	voidedFraud          = 5
	voidedFriendlyFraud  = 6
	voidedChargeback     = 7
	voidedUnacknowledged = 8
)

func (v voided) reason() entitlements.RevokeReason {
	switch {
	case v.chargeback:
		return entitlements.RevokeDispute
	case v.unacknowledgedged:
		return entitlements.RevokeRevoke
	default:
		return entitlements.RevokeRefund
	}
}

func (s *Service) reconcileVoided(ctx context.Context, t *tally) error {
	list, listErr := s.voidedTokens(ctx)
	for _, v := range list {
		if ctx.Err() != nil {
			return nil
		}
		if err := s.reconcileVoidedToken(ctx, t, v); err != nil {
			s.fail(ctx, t, "reconcile voided play purchase", err)
		}
	}
	return listErr
}

// voidedTokens returns one entry per token. On an error it returns what it read
// before it.
func (s *Service) voidedTokens(ctx context.Context) ([]voided, error) {
	var out []voided
	index := map[string]int{}
	pages := []string{""}
	for len(pages) <= maxVoidedPages {
		page, err := s.play.VoidedPurchases(ctx, pages[len(pages)-1])
		if err != nil {
			return out, err
		}
		for _, p := range page.Purchases {
			if p.Token == "" {
				continue
			}
			i, seen := index[p.Token]
			if !seen {
				i = len(out)
				index[p.Token] = i
				out = append(out, voided{token: p.Token})
			}
			switch p.Reason {
			case voidedFraud, voidedFriendlyFraud, voidedChargeback:
				out[i].chargeback = true
			case voidedUnacknowledged:
				out[i].unacknowledgedged = true
			}
		}
		if page.NextPageToken == "" {
			return out, nil
		}
		if slices.Contains(pages, page.NextPageToken) {
			return out, errors.New("voided purchases list repeats a page")
		}
		pages = append(pages, page.NextPageToken)
	}
	return out, errors.New("voided purchases list has too many pages")
}

func (s *Service) reconcileVoidedToken(ctx context.Context, t *tally, v voided) error {
	userID, err := s.holderID(ctx, v.token)
	if err != nil || userID == "" {
		return err
	}
	g, ok, err := s.stored(ctx, userID, v.token)
	if err != nil || !ok {
		return err
	}
	t.checked++
	if v.unacknowledgedged {
		err := s.noteOnce(ctx, userID, v.token, eventUnacknowledged, entitlements.OutcomeApplied, subscriptionevents.AlertUnacknowledgedRefund)
		if err != nil {
			return err
		}
	}
	switch {
	case g.Status == entitlements.StatusRevoked:
		return s.refineToDispute(ctx, g, v)
	case g.Source == entitlements.SourceGoogleLifetime:
		// Revoked from the list even while Google still says it is bought.
		return s.revokeLifetime(ctx, g, v.reason())
	default:
		// State decides: a refunded old order leaves a live subscription alone.
		return s.reconcileGrant(ctx, t, g, Origin{Source: entitlements.EventSourceReconcile, EventType: eventVoided, Revoked: v.reason()})
	}
}

// refineToDispute records a chargeback on a grant already revoked, which the
// notification cannot tell from a refund. Access does not change, so nobody is
// told.
func (s *Service) refineToDispute(ctx context.Context, g entitlements.Grant, v voided) error {
	if !v.chargeback || (g.RevokeReason != entitlements.RevokeRefund && g.RevokeReason != entitlements.RevokeRevoke) {
		return nil
	}
	c := change(g, s.now(), eventChargeback, func(g *entitlements.Grant) { g.RevokeReason = entitlements.RevokeDispute })
	c.Event.ExternalEventID = g.ExternalID + ":" + eventChargeback
	_, err := s.ledger.Write(ctx, g.UserID, func(entitlements.Cache, []entitlements.Grant) ([]entitlements.Change, error) {
		return []entitlements.Change{c}, nil
	})
	if errors.Is(err, entitlements.ErrUserNotFound) {
		return nil
	}
	return wrap("record chargeback", err)
}

func (s *Service) revokeLifetime(ctx context.Context, g entitlements.Grant, reason entitlements.RevokeReason) error {
	profile, err := s.profile(ctx, g.UserID)
	if err != nil || profile == nil {
		return err
	}
	c := change(g, s.now(), eventVoided, func(g *entitlements.Grant) {
		g.Status, g.RevokeReason = entitlements.StatusRevoked, reason
	})
	c.KeepLastEventAt = false
	_, err = s.write(ctx, profile, func(entitlements.Cache, []entitlements.Grant) ([]entitlements.Change, error) {
		return []entitlements.Change{c}, nil
	})
	return err
}

func (s *Service) reconcileOverlaps(ctx context.Context, t *tally) error {
	users, err := s.ledger.GoogleOverlapCandidates(ctx)
	if err != nil {
		return fmt.Errorf("list overlap candidates: %w", err)
	}
	for _, userID := range users {
		if ctx.Err() != nil {
			return nil
		}
		t.checked++
		if err := s.SettleOverlaps(ctx, userID); err != nil {
			s.fail(ctx, t, "reconcile subscription overlap", err)
		}
	}
	return nil
}
