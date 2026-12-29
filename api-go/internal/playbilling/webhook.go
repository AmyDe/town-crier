package playbilling

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

const maxPushBytes = 1 << 20

const (
	eventRejectedPush = "notification_rejected"
	eventUnverifiable = "unverifiable"
	eventRefundReview = "pending_refund_review"
)

const (
	subscriptionRevoked = "12"
	oneTimeRewarded     = "3"
	voidedSubscription  = "1"
	voidedOneTime       = "2"
)

var errAcknowledgeFailed = errors.New("acknowledge play purchase failed")

// notification is the part of a DeveloperNotification that billing uses. The
// numbers are json.Number so that a quoted one still decodes.
type notification struct {
	PackageName  string `json:"packageName"`
	Subscription *struct {
		NotificationType json.Number `json:"notificationType"`
		PurchaseToken    string      `json:"purchaseToken"`
	} `json:"subscriptionNotification"`
	OneTime *struct {
		NotificationType json.Number `json:"notificationType"`
		PurchaseToken    string      `json:"purchaseToken"`
	} `json:"oneTimeProductNotification"`
	Voided *struct {
		PurchaseToken string      `json:"purchaseToken"`
		ProductType   json.Number `json:"productType"`
	} `json:"voidedPurchaseNotification"`
	RefundReview *struct {
		PendingRefundToken string `json:"pendingRefundToken"`
	} `json:"pendingRefundReviewNotification"`
	Test *struct{} `json:"testNotification"`
}

// webhook answers 204 to everything a redelivery cannot change.
func (h *handler) webhook(w http.ResponseWriter, r *http.Request) {
	if h.svc == nil || h.svc.push == nil {
		h.writeError(w, r, http.StatusServiceUnavailable, "billing_unavailable", "Google Play purchases are not available.")
		return
	}
	ctx := r.Context()
	scheme, token, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	err := errors.New("no bearer token")
	if strings.EqualFold(scheme, "Bearer") && token != "" {
		err = h.svc.push.verify(ctx, token)
	}
	if errors.Is(err, errPushKeysUnavailable) {
		platform.RespondRequestError(w, r, h.logger, "verify play notification sender", err)
		return
	}
	if err != nil {
		// The reason is dropped: it can quote the token.
		h.logger.WarnContext(ctx, "play notification sender refused")
		h.writeError(w, r, http.StatusUnauthorized, "unauthorized", "The sender could not be verified.")
		return
	}

	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPushBytes))
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		err = h.svc.rejectPush(ctx, "")
	case err == nil:
		err = h.svc.handlePush(ctx, body)
	}
	if err != nil {
		platform.RespondRequestError(w, r, h.logger, "play notification failed", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// handlePush applies one authenticated Pub/Sub push. A message is only a
// signal: the state is always fetched. The message id is recorded last, so a
// failure part way leaves the redelivery to run every step again.
func (s *Service) handlePush(ctx context.Context, body []byte) error {
	var envelope struct {
		Message struct {
			Data      string `json:"data"`
			MessageID string `json:"messageId"`
		} `json:"message"`
	}
	if json.Unmarshal(body, &envelope) != nil || envelope.Message.MessageID == "" {
		return s.rejectPush(ctx, "")
	}
	id := envelope.Message.MessageID
	data, err := base64.StdEncoding.DecodeString(envelope.Message.Data)
	var n notification
	if err != nil || json.Unmarshal(data, &n) != nil || n.PackageName != s.cfg.PackageName {
		return s.rejectPush(ctx, id)
	}
	seen, err := s.ledger.Seen(ctx, entitlements.EventSourceGoogle, id)
	if err != nil {
		return fmt.Errorf("check message: %w", err)
	}
	if seen {
		return nil
	}

	switch {
	case n.Subscription != nil:
		kind := n.Subscription.NotificationType.String()
		origin := pushOrigin("subscription_notification_" + kind)
		if kind == subscriptionRevoked {
			origin.Revoked = entitlements.RevokeRevoke
		}
		return s.applyPush(ctx, id, n.Subscription.PurchaseToken, origin, s.ApplySubscription)
	case n.OneTime != nil:
		kind := n.OneTime.NotificationType.String()
		origin := pushOrigin("one_time_notification_" + kind)
		if kind == oneTimeRewarded {
			return s.recordPush(ctx, id, origin.EventType, "", Applied{Outcome: entitlements.OutcomeIgnored})
		}
		return s.applyPush(ctx, id, n.OneTime.PurchaseToken, origin, s.ApplyLifetime)
	case n.Voided != nil:
		// The notification gives no reason, and it names one order: a
		// subscription that Google still calls live keeps its access.
		kind := n.Voided.ProductType.String()
		origin := pushOrigin("voided_purchase_" + kind)
		origin.Revoked = entitlements.RevokeRefund
		switch kind {
		case voidedSubscription:
			return s.applyPush(ctx, id, n.Voided.PurchaseToken, origin, s.ApplySubscription)
		case voidedOneTime:
			return s.applyPush(ctx, id, n.Voided.PurchaseToken, origin, s.ApplyLifetime)
		}
		return s.recordPush(ctx, id, origin.EventType, "", Applied{Outcome: entitlements.OutcomeIgnored})
	case n.RefundReview != nil:
		return s.reviewRefund(ctx, id, n.RefundReview.PendingRefundToken)
	case n.Test != nil:
		s.logger.InfoContext(ctx, "play test notification received")
		return nil
	default:
		return s.recordPush(ctx, id, "unknown_notification", "", Applied{Outcome: entitlements.OutcomeIgnored})
	}
}

func pushOrigin(eventType string) Origin {
	return Origin{Source: entitlements.EventSourceGoogle, EventType: eventType}
}

type applyFunc func(ctx context.Context, token string, origin Origin, callerUserID string) (Applied, error)

func (s *Service) applyPush(ctx context.Context, id, token string, origin Origin, apply applyFunc) error {
	if token == "" {
		return s.rejectPush(ctx, id)
	}
	applied, err := apply(ctx, token, origin, "")
	if err != nil {
		return err
	}
	if applied.AckFailed {
		return errAcknowledgeFailed
	}
	if applied.Rejection == RejectionMissing || applied.Rejection == RejectionRefused {
		err := s.alertOnce(ctx, token, origin, eventUnverifiable, entitlements.OutcomeRejected, subscriptionevents.AlertRejected)
		if err != nil {
			return err
		}
	}
	return s.recordPush(ctx, id, origin.EventType, token, applied)
}

func (s *Service) recordPush(ctx context.Context, id, eventType, token string, applied Applied) error {
	record := entitlements.Event{
		Source:          entitlements.EventSourceGoogle,
		ExternalEventID: id,
		EventType:       eventType,
		GrantExternalID: token,
		Outcome:         applied.Outcome,
	}
	if applied.UserID != "" {
		_, err := s.ledger.Note(ctx, applied.UserID, record)
		if !errors.Is(err, entitlements.ErrUserNotFound) {
			return wrap("record message", err)
		}
		record.Outcome = entitlements.OutcomeNoUser
	}
	_, err := s.ledger.Record(ctx, record)
	return wrap("record message", err)
}

// rejectPush records a message no redelivery can fix, and alerts the first time
// for its id.
func (s *Service) rejectPush(ctx context.Context, id string) error {
	return s.alertMessage(ctx, entitlements.Event{
		ExternalEventID: id,
		EventType:       eventRejectedPush,
		Outcome:         entitlements.OutcomeRejected,
	}, subscriptionevents.AlertRejected)
}

// reviewRefund tells the owner of a chargeback question. Nothing is sent to
// Google, and only a hash of the request's token is kept.
func (s *Service) reviewRefund(ctx context.Context, id, pendingToken string) error {
	if pendingToken == "" {
		return s.rejectPush(ctx, id)
	}
	sum := sha256.Sum256([]byte(pendingToken))
	err := s.alertMessage(ctx, entitlements.Event{
		ExternalEventID: eventRefundReview + ":" + hex.EncodeToString(sum[:]),
		EventType:       eventRefundReview,
		Outcome:         entitlements.OutcomeIgnored,
	}, subscriptionevents.AlertChargebackReview)
	if err != nil {
		return err
	}
	return s.recordPush(ctx, id, eventRefundReview, "", Applied{Outcome: entitlements.OutcomeIgnored})
}

func (s *Service) alertMessage(ctx context.Context, e entitlements.Event, kind subscriptionevents.AlertKind) error {
	e.Source = entitlements.EventSourceGoogle
	recorded, err := s.ledger.Record(ctx, e)
	if err != nil {
		return fmt.Errorf("record %s: %w", e.EventType, err)
	}
	if recorded != entitlements.OutcomeDuplicate {
		s.alert(ctx, kind)
	}
	return nil
}

func wrap(op string, err error) error {
	if err != nil {
		return fmt.Errorf("%s: %w", op, err)
	}
	return nil
}
