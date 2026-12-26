package billing

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// Errors returned by StripeClient. Neither carries Stripe's message, which can
// hold ids and email addresses.
var (
	// ErrMissing means Stripe has no object with the requested id.
	ErrMissing = errors.New("billing: stripe object not found")
	// ErrCustomerMissing means the customer named in a request is gone.
	ErrCustomerMissing = errors.New("billing: stripe customer not found")
)

// APIError is any other error response from Stripe.
type APIError struct {
	Status     int
	Type, Code string
	Param      string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("stripe: status %d type %q code %q param %q", e.Status, e.Type, e.Code, e.Param)
}

// Subscription is the part of a Stripe subscription billing uses. Its status is
// Stripe's own, and UserID is the user_id metadata.
type Subscription struct {
	ID, CustomerID, UserID, Status       string
	PriceID, LatestInvoiceID             string
	CurrentPeriodStart, CurrentPeriodEnd time.Time
	Created, CancelAt                    time.Time
	CancelAtPeriodEnd, HadTrial          bool
	// EndedAt is when an ended subscription stopped; CancelComment is what its
	// canceller recorded.
	EndedAt       time.Time
	CancelComment string
}

// Invoice is what an invoice took and the service period it paid for.
type Invoice struct {
	AmountPaid             int64
	PeriodStart, PeriodEnd time.Time
}

// ScheduledPrice is the price a subscription moves to at the end of the paid
// period. The zero value means that no change is waiting.
type ScheduledPrice struct {
	PriceID  string
	StartsAt time.Time
}

func (s Subscription) renewing() bool { return !s.CancelAtPeriodEnd && s.CancelAt.IsZero() }

// CheckoutSession is a completed or open Stripe Checkout Session. CardCountry
// is the ISO country of the card used, empty when Stripe reports none.
type CheckoutSession struct {
	ID, Mode, PaymentStatus         string
	UserID, Plan, CustomerID        string
	SubscriptionID, PaymentIntentID string
	CardCountry                     string
	Created                         time.Time
}

// SessionParams describes a Checkout Session to create. TrialDays is 0 for no
// trial.
type SessionParams struct {
	CustomerID, UserID, Plan, PriceID string
	Lifetime                          bool
	TrialDays                         int64
	SuccessURL, CancelURL, TermsURL   string
}

type stripeAPI interface {
	CreateCustomer(ctx context.Context, userID, email, idempotencyKey string) (string, error)
	CreateCheckoutSession(ctx context.Context, p SessionParams, idempotencyKey string) (id, url string, err error)
	CreatePortalSession(ctx context.Context, customerID, returnURL string) (string, error)
	CheckoutSession(ctx context.Context, id string) (CheckoutSession, error)
	Subscription(ctx context.Context, id string) (Subscription, error)
	ScheduledPrice(ctx context.Context, subscriptionID string) (ScheduledPrice, error)
	CustomerSubscriptions(ctx context.Context, customerID string) ([]Subscription, error)
	CancelSubscription(ctx context.Context, id string) error
	CancelWithComment(ctx context.Context, id, comment string) error
	DeleteCustomer(ctx context.Context, id string) error
	Invoice(ctx context.Context, id string) (Invoice, error)
	PaidPaymentIntents(ctx context.Context, invoiceID string) ([]string, error)
	RefundedPence(ctx context.Context, paymentIntentID string) (int64, error)
	Refund(ctx context.Context, paymentIntentID string, amountPence int64, idempotencyKey string) error
	DisputeCustomer(ctx context.Context, disputeID string) (string, error)
	ChargeRefund(ctx context.Context, chargeID string) (paymentIntentID string, refundedInFull bool, err error)
}
