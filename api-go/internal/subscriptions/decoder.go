package subscriptions

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// PayloadError signals a decoded Apple payload that is malformed or missing a
// required field. The verify/webhook endpoints map it to a 400
// invalid_transaction_payload / invalid_notification_payload, whereas a
// *JWSVerificationError maps to a 401.
type PayloadError struct {
	Message string
}

func (e *PayloadError) Error() string { return e.Message }

// TransactionTypeNonConsumable is the Apple transaction type of a one-off,
// non-renewing purchase such as the Pro lifetime product.
const TransactionTypeNonConsumable = "Non-Consumable"

// OfferDiscountFreeTrial is Apple's offerDiscountType for a free-trial window.
const OfferDiscountFreeTrial = "FREE_TRIAL"

// DecodedTransaction is the decoded JWSTransactionDecodedPayload (StoreKit 2).
// Dates are converted from Apple's Unix epoch milliseconds to UTC time.
// RevocationDate is the zero time unless Apple refunded or revoked the
// transaction; Type and OfferDiscountType are empty when the payload omits them.
type DecodedTransaction struct {
	TransactionID         string
	OriginalTransactionID string
	ProductID             string
	BundleID              string
	PurchaseDate          time.Time
	ExpiresDate           time.Time
	RevocationDate        time.Time
	Type                  string
	OfferDiscountType     string
	Environment           string
	// SignedDate is when Apple signed the payload; zero when omitted.
	SignedDate time.Time
	// AppAccountToken is the UUID the app attached to the purchase, in
	// canonical lowercase form; empty when omitted or not a UUID.
	AppAccountToken string
}

// IsFreeTrial reports whether the transaction's window is a free trial.
func (t DecodedTransaction) IsFreeTrial() bool { return t.OfferDiscountType == OfferDiscountFreeTrial }

// DecodedNotification is the decoded App Store Server Notification v2
// (responseBodyV2DecodedPayload). The signed JWS strings for the transaction
// and renewal info are nested under data; Subtype and SignedRenewalInfo are
// optional (empty when absent).
type DecodedNotification struct {
	NotificationType      string
	Subtype               string
	NotificationUUID      string
	SignedTransactionInfo string
	SignedRenewalInfo     string
	// AutoRenew is the verified auto-renew status from SignedRenewalInfo. It is
	// nil when the renewal info is absent or could not be verified or decoded;
	// DecodeNotification never sets it.
	AutoRenew *bool
	// GracePeriodExpiresDate is the verified billing grace period end from
	// SignedRenewalInfo. It is zero when unavailable; DecodeNotification never
	// sets it.
	GracePeriodExpiresDate time.Time
	// SignedDate is when Apple signed the notification; zero when omitted.
	SignedDate time.Time
}

type appleTransactionPayload struct {
	TransactionID         string `json:"transactionId"`
	OriginalTransactionID string `json:"originalTransactionId"`
	ProductID             string `json:"productId"`
	BundleID              string `json:"bundleId"`
	PurchaseDate          int64  `json:"purchaseDate"`
	ExpiresDate           int64  `json:"expiresDate"`
	RevocationDate        int64  `json:"revocationDate"`
	Type                  string `json:"type"`
	OfferDiscountType     string `json:"offerDiscountType"`
	Environment           string `json:"environment"`
	SignedDate            int64  `json:"signedDate"`
	// Raw so that an unexpected type cannot fail the whole transaction.
	AppAccountToken json.RawMessage `json:"appAccountToken"`
}

type appleNotificationPayload struct {
	NotificationType string                 `json:"notificationType"`
	Subtype          string                 `json:"subtype"`
	NotificationUUID string                 `json:"notificationUUID"`
	SignedDate       int64                  `json:"signedDate"`
	Data             *appleNotificationData `json:"data"`
}

type appleNotificationData struct {
	SignedTransactionInfo string `json:"signedTransactionInfo"`
	SignedRenewalInfo     string `json:"signedRenewalInfo"`
}

// DecodeTransaction maps the verified JWS transaction JSON onto a
// DecodedTransaction.
func DecodeTransaction(jsonStr string) (DecodedTransaction, error) {
	if strings.TrimSpace(jsonStr) == "" {
		return DecodedTransaction{}, &PayloadError{Message: "The transaction JSON is empty."}
	}

	var p appleTransactionPayload
	if err := json.Unmarshal([]byte(jsonStr), &p); err != nil {
		return DecodedTransaction{}, &PayloadError{Message: "The transaction JSON is malformed."}
	}

	for _, req := range []struct{ value, field string }{
		{p.TransactionID, "transactionId"},
		{p.OriginalTransactionID, "originalTransactionId"},
		{p.ProductID, "productId"},
		{p.BundleID, "bundleId"},
		{p.Environment, "environment"},
	} {
		if req.value == "" {
			return DecodedTransaction{}, missingField("transaction", req.field)
		}
	}

	return DecodedTransaction{
		TransactionID:         p.TransactionID,
		OriginalTransactionID: p.OriginalTransactionID,
		ProductID:             p.ProductID,
		BundleID:              p.BundleID,
		PurchaseDate:          time.UnixMilli(p.PurchaseDate).UTC(),
		ExpiresDate:           time.UnixMilli(p.ExpiresDate).UTC(),
		RevocationDate:        optionalMillis(p.RevocationDate),
		Type:                  p.Type,
		OfferDiscountType:     p.OfferDiscountType,
		Environment:           p.Environment,
		SignedDate:            optionalMillis(p.SignedDate),
		AppAccountToken:       optionalUUID(p.AppAccountToken),
	}, nil
}

// DecodeNotification maps the verified outer JWS notification JSON onto a
// DecodedNotification.
func DecodeNotification(jsonStr string) (DecodedNotification, error) {
	if strings.TrimSpace(jsonStr) == "" {
		return DecodedNotification{}, &PayloadError{Message: "The notification JSON is empty."}
	}

	var p appleNotificationPayload
	if err := json.Unmarshal([]byte(jsonStr), &p); err != nil {
		return DecodedNotification{}, &PayloadError{Message: "The notification JSON is malformed."}
	}

	if p.NotificationType == "" {
		return DecodedNotification{}, missingField("notification", "notificationType")
	}
	if p.NotificationUUID == "" {
		return DecodedNotification{}, missingField("notification", "notificationUUID")
	}
	var signedTxn, signedRenewal string
	if p.Data != nil {
		signedTxn = p.Data.SignedTransactionInfo
		signedRenewal = p.Data.SignedRenewalInfo
	}
	if signedTxn == "" {
		return DecodedNotification{}, missingField("notification", "data.signedTransactionInfo")
	}

	return DecodedNotification{
		NotificationType:      p.NotificationType,
		Subtype:               p.Subtype,
		NotificationUUID:      p.NotificationUUID,
		SignedTransactionInfo: signedTxn,
		SignedRenewalInfo:     signedRenewal,
		SignedDate:            optionalMillis(p.SignedDate),
	}, nil
}

func optionalUUID(raw json.RawMessage) string {
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return ""
	}
	id, err := uuid.Parse(s)
	if err != nil {
		return ""
	}
	return id.String()
}

func optionalMillis(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}

func missingField(subject, field string) error {
	return &PayloadError{Message: fmt.Sprintf("The %s JSON is missing the required '%s' field.", subject, field)}
}

// DecodedRenewalInfo is the decoded JWSRenewalInfoDecodedPayload (StoreKit 2),
// reduced to the fields this service uses. AutoRenewEnabled is true when Apple
// reports autoRenewStatus 1 and false for 0. GracePeriodExpiresDate is zero when
// omitted.
type DecodedRenewalInfo struct {
	AutoRenewEnabled       bool
	GracePeriodExpiresDate time.Time
}

type appleRenewalPayload struct {
	AutoRenewStatus        *int  `json:"autoRenewStatus"`
	GracePeriodExpiresDate int64 `json:"gracePeriodExpiresDate"`
}

// DecodeRenewalInfo maps the verified signedRenewalInfo JSON onto a
// DecodedRenewalInfo. A missing or unrecognised autoRenewStatus is a
// *PayloadError so callers can leave the stored value unchanged.
func DecodeRenewalInfo(jsonStr string) (DecodedRenewalInfo, error) {
	if strings.TrimSpace(jsonStr) == "" {
		return DecodedRenewalInfo{}, &PayloadError{Message: "The renewal info JSON is empty."}
	}

	var p appleRenewalPayload
	if err := json.Unmarshal([]byte(jsonStr), &p); err != nil {
		return DecodedRenewalInfo{}, &PayloadError{Message: "The renewal info JSON is malformed."}
	}
	if p.AutoRenewStatus == nil || (*p.AutoRenewStatus != 0 && *p.AutoRenewStatus != 1) {
		return DecodedRenewalInfo{}, missingField("renewal info", "autoRenewStatus")
	}
	return DecodedRenewalInfo{
		AutoRenewEnabled:       *p.AutoRenewStatus == 1,
		GracePeriodExpiresDate: optionalMillis(p.GracePeriodExpiresDate),
	}, nil
}
