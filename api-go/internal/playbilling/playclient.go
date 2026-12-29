package playbilling

import (
	"context"
	"errors"
	"time"
)

// Errors returned by Client. None carries Google's message or the request URL,
// which holds the purchase token.
var (
	// ErrMissing means Google has no purchase for the token (404 or 410).
	ErrMissing = errors.New("playbilling: purchase not found")
	// ErrRejected means Google refused the request with any other 4xx that a
	// retry cannot fix.
	ErrRejected = errors.New("playbilling: request rejected by google")
	// ErrUnavailable means the call failed and can be retried: 401, 403, 429,
	// 5xx, a timeout, a transport failure or an unreadable reply.
	ErrUnavailable = errors.New("playbilling: google play unavailable")
)

// SubscriptionPurchaseV2 states.
const (
	statePending          = "SUBSCRIPTION_STATE_PENDING"
	stateActive           = "SUBSCRIPTION_STATE_ACTIVE"
	statePaused           = "SUBSCRIPTION_STATE_PAUSED"
	stateGrace            = "SUBSCRIPTION_STATE_IN_GRACE_PERIOD"
	stateOnHold           = "SUBSCRIPTION_STATE_ON_HOLD"
	stateCanceled         = "SUBSCRIPTION_STATE_CANCELED"
	stateExpired          = "SUBSCRIPTION_STATE_EXPIRED"
	statePurchaseCanceled = "SUBSCRIPTION_STATE_PENDING_PURCHASE_CANCELED"
)

// ProductPurchaseV2 states.
const (
	purchasePurchased = "PURCHASED"
	purchaseCancelled = "CANCELLED"
	purchasePending   = "PENDING"
)

// CancellationType says how CancelSubscription ends a subscription.
type CancellationType string

// CancellationType values as Google spells them.
const (
	// CancelStopRenewals stops renewal and leaves access to the period end.
	CancelStopRenewals CancellationType = "USER_REQUESTED_STOP_RENEWALS"
	// CancelStopPayments also stops the user restoring the subscription.
	CancelStopPayments CancellationType = "DEVELOPER_REQUESTED_STOP_PAYMENTS"
)

// Subscription is the part of a SubscriptionPurchaseV2 that billing uses.
// AccountID and ExpiredAccountID are obfuscated account ids.
type Subscription struct {
	State            string
	AckPending       bool
	Test             bool
	AccountID        string
	LinkedToken      string
	ExpiredToken     string
	ExpiredAccountID string
	StartTime        time.Time
	Items            []LineItem
}

// LineItem is one plan of a subscription purchase. ExpiryTime is zero for a
// plan that has not started.
type LineItem struct {
	ProductID, BasePlanID string
	ExpiryTime            time.Time
	AutoRenew             bool
	DeferredReplacement   bool
	FreeTrial             bool
}

// ProductPurchase is the part of a ProductPurchaseV2 that billing uses.
type ProductPurchase struct {
	State       string
	AckPending  bool
	Test        bool
	AccountID   string
	CompletedAt time.Time
	ProductIDs  []string
}

// VoidedPurchase is a purchase Google refunded, revoked or lost to a
// chargeback. Reason is Google's voidedReason.
type VoidedPurchase struct {
	Token  string
	Reason int
}

// VoidedPage is one page of the voided purchases list. NextPageToken is empty
// on the last page.
type VoidedPage struct {
	Purchases     []VoidedPurchase
	NextPageToken string
}

type playAPI interface {
	VoidedPurchases(ctx context.Context, pageToken string) (VoidedPage, error)
	Subscription(ctx context.Context, token string) (Subscription, error)
	Product(ctx context.Context, token string) (ProductPurchase, error)
	AcknowledgeSubscription(ctx context.Context, productID, token string) error
	AcknowledgeProduct(ctx context.Context, productID, token string) error
	CancelSubscription(ctx context.Context, token string, how CancellationType) error
}
