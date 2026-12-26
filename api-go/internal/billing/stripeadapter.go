package billing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	stripe "github.com/stripe/stripe-go/v87"
	"github.com/stripe/stripe-go/v87/webhook"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"

	"github.com/AmyDe/town-crier/api-go/internal/platform"
)

// APIVersion is the Stripe API version billing is written against. The SDK
// sends its own, so a test fails when an SDK upgrade moves it.
const APIVersion = "2026-12-16.endive"

const (
	stripeTimeout = 10 * time.Second

	// These must match the refund rules in internal/legal/resources/terms.json.
	subscriptionConsentFormat = "I agree to the [Terms](%s), which explain how to cancel and get a refund. I want access to start now."
	lifetimeConsentFormat     = "I agree to the [Terms](%s). I want access to start now, and I understand that I lose my 14-day right to cancel once it starts."
)

// NewHTTPClient returns the timed, otel-instrumented client for Stripe calls.
func NewHTTPClient() *http.Client {
	return newHTTPClient(http.DefaultTransport)
}

func newHTTPClient(base http.RoundTripper, opts ...otelhttp.Option) *http.Client {
	client := &http.Client{Timeout: stripeTimeout}
	// Innermost, so it overwrites the span's url.full (which holds ids) after
	// otelhttp starts the span.
	client.Transport = &platform.RedactingTransport{Next: base, Redact: redactStripeURL}
	return platform.WrapHTTPClient(client, func(string, *http.Request) string {
		return "Stripe API"
	}, opts...)
}

// redactStripeURL keeps the resource name only: later segments and the query
// hold object ids.
func redactStripeURL(r *http.Request) string {
	parts := strings.SplitN(strings.TrimPrefix(r.URL.Path, "/"), "/", 3)
	return r.URL.Scheme + "://" + r.URL.Host + "/" + strings.Join(parts[:min(len(parts), 2)], "/")
}

// StripeClient is the Stripe API over the official SDK.
type StripeClient struct {
	sc *stripe.Client
}

// NewStripeClient returns a client using secretKey. httpClient should come from
// NewHTTPClient. A non-empty baseURL replaces the Stripe API host.
func NewStripeClient(secretKey string, httpClient *http.Client, baseURL string) *StripeClient {
	cfg := &stripe.BackendConfig{
		HTTPClient:        httpClient,
		LeveledLogger:     &stripe.LeveledLogger{Level: stripe.LevelNull},
		MaxNetworkRetries: stripe.Int64(1),
		EnableTelemetry:   stripe.Bool(false),
	}
	if baseURL != "" {
		cfg.URL = stripe.String(baseURL)
	}
	return &StripeClient{sc: stripe.NewClient(secretKey, stripe.WithBackends(stripe.NewBackendsWithConfig(cfg)))}
}

// sanitise drops Stripe's messages and the request URL, which can carry ids and
// email addresses.
func sanitise(op string, err error) error {
	var se *stripe.Error
	if errors.As(err, &se) {
		if se.Code == stripe.ErrorCodeResourceMissing {
			if se.Param == "customer" {
				return fmt.Errorf("stripe %s: %w", op, ErrCustomerMissing)
			}
			return fmt.Errorf("stripe %s: %w", op, ErrMissing)
		}
		return fmt.Errorf("stripe %s: %w", op,
			&APIError{Status: se.HTTPStatusCode, Type: string(se.Type), Code: string(se.Code), Param: se.Param})
	}
	var ue *url.Error
	if errors.As(err, &ue) {
		return fmt.Errorf("stripe %s: %w", op, ue.Err)
	}
	return fmt.Errorf("stripe %s: request failed", op)
}

// CreateCustomer creates a customer holding the user id and, when known, the
// email Stripe sends receipts to.
func (c *StripeClient) CreateCustomer(ctx context.Context, userID, email, idempotencyKey string) (string, error) {
	params := &stripe.CustomerCreateParams{Metadata: map[string]string{"user_id": userID}}
	if email != "" {
		params.Email = stripe.String(email)
	}
	params.SetIdempotencyKey(idempotencyKey)
	cus, err := c.sc.V1Customers.Create(ctx, params)
	if err != nil {
		return "", sanitise("create customer", err)
	}
	return cus.ID, nil
}

// CreateCheckoutSession creates a card-only GBP Checkout Session that records
// consent to immediate supply.
func (c *StripeClient) CreateCheckoutSession(ctx context.Context, p SessionParams, idempotencyKey string) (string, string, error) {
	metadata := map[string]string{"user_id": p.UserID, "plan": p.Plan}
	consentFormat := subscriptionConsentFormat
	if p.Lifetime {
		consentFormat = lifetimeConsentFormat
	}
	params := &stripe.CheckoutSessionCreateParams{
		Customer:          stripe.String(p.CustomerID),
		ClientReferenceID: stripe.String(p.UserID),
		Metadata:          metadata,
		Currency:          stripe.String(string(stripe.CurrencyGBP)),
		// Only cards report the country the UK-only rule needs.
		AllowedPaymentMethodTypes: []*string{stripe.String("card")},
		LineItems: []*stripe.CheckoutSessionCreateLineItemParams{
			{Price: stripe.String(p.PriceID), Quantity: stripe.Int64(1)},
		},
		ConsentCollection: &stripe.CheckoutSessionCreateConsentCollectionParams{TermsOfService: stripe.String("required")},
		CustomText: &stripe.CheckoutSessionCreateCustomTextParams{
			TermsOfServiceAcceptance: &stripe.CheckoutSessionCreateCustomTextTermsOfServiceAcceptanceParams{
				Message: stripe.String(fmt.Sprintf(consentFormat, p.TermsURL)),
			},
		},
		SuccessURL: stripe.String(p.SuccessURL),
		CancelURL:  stripe.String(p.CancelURL),
	}
	if p.Lifetime {
		params.Mode = stripe.String(string(stripe.CheckoutSessionModePayment))
		params.PaymentIntentData = &stripe.CheckoutSessionCreatePaymentIntentDataParams{Metadata: metadata}
	} else {
		params.Mode = stripe.String(string(stripe.CheckoutSessionModeSubscription))
		params.SubscriptionData = &stripe.CheckoutSessionCreateSubscriptionDataParams{Metadata: metadata}
		if p.TrialDays > 0 {
			params.SubscriptionData.TrialPeriodDays = stripe.Int64(p.TrialDays)
		}
	}
	params.SetIdempotencyKey(idempotencyKey)
	s, err := c.sc.V1CheckoutSessions.Create(ctx, params)
	if err != nil {
		return "", "", sanitise("create checkout session", err)
	}
	return s.ID, s.URL, nil
}

// CreatePortalSession returns a Customer Portal URL for the customer.
func (c *StripeClient) CreatePortalSession(ctx context.Context, customerID, returnURL string) (string, error) {
	s, err := c.sc.V1BillingPortalSessions.Create(ctx, &stripe.BillingPortalSessionCreateParams{
		Customer:  stripe.String(customerID),
		ReturnURL: stripe.String(returnURL),
	})
	if err != nil {
		return "", sanitise("create portal session", err)
	}
	return s.URL, nil
}

// CheckoutSession fetches the session with the card that paid for it.
func (c *StripeClient) CheckoutSession(ctx context.Context, id string) (CheckoutSession, error) {
	params := &stripe.CheckoutSessionRetrieveParams{}
	for _, field := range []string{
		"subscription.default_payment_method",
		"payment_intent.payment_method",
		"setup_intent.payment_method",
	} {
		params.AddExpand(field)
	}
	s, err := c.sc.V1CheckoutSessions.Retrieve(ctx, id, params)
	if err != nil {
		return CheckoutSession{}, sanitise("fetch checkout session", err)
	}
	out := CheckoutSession{
		ID:            s.ID,
		Mode:          string(s.Mode),
		PaymentStatus: string(s.PaymentStatus),
		UserID:        s.Metadata["user_id"],
		Plan:          s.Metadata["plan"],
		Created:       unix(s.Created),
	}
	if s.Customer != nil {
		out.CustomerID = s.Customer.ID
	}
	var methods []*stripe.PaymentMethod
	if s.Subscription != nil {
		out.SubscriptionID = s.Subscription.ID
		methods = append(methods, s.Subscription.DefaultPaymentMethod)
	}
	if s.PaymentIntent != nil {
		out.PaymentIntentID = s.PaymentIntent.ID
		methods = append(methods, s.PaymentIntent.PaymentMethod)
	}
	if s.SetupIntent != nil {
		methods = append(methods, s.SetupIntent.PaymentMethod)
	}
	for _, m := range methods {
		if m != nil && m.Card != nil && m.Card.Country != "" {
			out.CardCountry = m.Card.Country
			break
		}
	}
	return out, nil
}

// Subscription fetches one subscription.
func (c *StripeClient) Subscription(ctx context.Context, id string) (Subscription, error) {
	s, err := c.sc.V1Subscriptions.Retrieve(ctx, id, nil)
	if err != nil {
		return Subscription{}, sanitise("fetch subscription", err)
	}
	return subscriptionFrom(s), nil
}

// ScheduledPrice returns the first later phase of the subscription's schedule
// that changes its price.
func (c *StripeClient) ScheduledPrice(ctx context.Context, subscriptionID string) (ScheduledPrice, error) {
	params := &stripe.SubscriptionRetrieveParams{}
	params.AddExpand("schedule")
	s, err := c.sc.V1Subscriptions.Retrieve(ctx, subscriptionID, params)
	if err != nil {
		return ScheduledPrice{}, sanitise("fetch schedule", err)
	}
	if s.Schedule == nil || s.Schedule.CurrentPhase == nil {
		return ScheduledPrice{}, nil
	}
	current := subscriptionFrom(s).PriceID
	for _, phase := range s.Schedule.Phases {
		if phase.StartDate <= s.Schedule.CurrentPhase.StartDate || len(phase.Items) == 0 || phase.Items[0].Price == nil {
			continue
		}
		if id := phase.Items[0].Price.ID; id != current {
			return ScheduledPrice{PriceID: id, StartsAt: unix(phase.StartDate)}, nil
		}
	}
	return ScheduledPrice{}, nil
}

// CustomerSubscriptions returns the customer's subscriptions of every status.
func (c *StripeClient) CustomerSubscriptions(ctx context.Context, customerID string) ([]Subscription, error) {
	var out []Subscription
	list := c.sc.V1Subscriptions.List(ctx, &stripe.SubscriptionListParams{
		Customer: stripe.String(customerID),
		Status:   stripe.String("all"),
	})
	for s, err := range list.All(ctx) {
		if err != nil {
			return nil, sanitise("list subscriptions", err)
		}
		out = append(out, subscriptionFrom(s))
	}
	return out, nil
}

// CancelSubscription cancels at once, without proration. An already cancelled
// or missing subscription counts as done.
func (c *StripeClient) CancelSubscription(ctx context.Context, id string) error {
	return c.CancelWithComment(ctx, id, "")
}

// CancelWithComment is CancelSubscription recording comment on the
// cancellation.
func (c *StripeClient) CancelWithComment(ctx context.Context, id, comment string) error {
	params := &stripe.SubscriptionCancelParams{}
	if comment != "" {
		params.CancellationDetails = &stripe.SubscriptionCancelCancellationDetailsParams{Comment: stripe.String(comment)}
	}
	params.SetIdempotencyKey(idempotencyKey("cancel", id, comment))
	_, err := c.sc.V1Subscriptions.Cancel(ctx, id, params)
	if err == nil {
		return nil
	}
	err = sanitise("cancel subscription", err)
	if errors.Is(err, ErrMissing) {
		return nil
	}
	if s, fetchErr := c.Subscription(ctx, id); fetchErr == nil && s.Status == string(stripe.SubscriptionStatusCanceled) {
		return nil
	}
	return err
}

// PaidPaymentIntents returns the PaymentIntents that paid the invoice.
func (c *StripeClient) PaidPaymentIntents(ctx context.Context, invoiceID string) ([]string, error) {
	var out []string
	list := c.sc.V1InvoicePayments.List(ctx, &stripe.InvoicePaymentListParams{
		Invoice: stripe.String(invoiceID),
		Status:  stripe.String("paid"),
	})
	for p, err := range list.All(ctx) {
		if err != nil {
			return nil, sanitise("list invoice payments", err)
		}
		if p.Payment != nil && p.Payment.PaymentIntent != nil {
			out = append(out, p.Payment.PaymentIntent.ID)
		}
	}
	return out, nil
}

// DeleteCustomer deletes the customer. A missing one counts as done.
func (c *StripeClient) DeleteCustomer(ctx context.Context, id string) error {
	_, err := c.sc.V1Customers.Delete(ctx, id, nil)
	if err == nil {
		return nil
	}
	err = sanitise("delete customer", err)
	if errors.Is(err, ErrMissing) || errors.Is(err, ErrCustomerMissing) {
		return nil
	}
	return err
}

// Invoice returns the amount paid and the latest service period billed. The
// invoice's own period fields describe usage, not what was bought, so the
// period comes from its lines.
func (c *StripeClient) Invoice(ctx context.Context, id string) (Invoice, error) {
	inv, err := c.sc.V1Invoices.Retrieve(ctx, id, nil)
	if err != nil {
		return Invoice{}, sanitise("fetch invoice", err)
	}
	out := Invoice{AmountPaid: inv.AmountPaid}
	if inv.Lines != nil {
		for _, line := range inv.Lines.Data {
			if line.Period != nil && unix(line.Period.End).After(out.PeriodEnd) {
				out.PeriodStart, out.PeriodEnd = unix(line.Period.Start), unix(line.Period.End)
			}
		}
	}
	return out, nil
}

// RefundedPence returns what has been refunded, or is being refunded, on the
// payment.
func (c *StripeClient) RefundedPence(ctx context.Context, paymentIntentID string) (int64, error) {
	var total int64
	list := c.sc.V1Refunds.List(ctx, &stripe.RefundListParams{PaymentIntent: stripe.String(paymentIntentID)})
	for r, err := range list.All(ctx) {
		if err != nil {
			return 0, sanitise("list refunds", err)
		}
		if r.Status != stripe.RefundStatusFailed && r.Status != stripe.RefundStatusCanceled {
			total += r.Amount
		}
	}
	return total, nil
}

// Refund returns amountPence of the payment, or all of it when amountPence is
// 0. An already refunded charge counts as done.
func (c *StripeClient) Refund(ctx context.Context, paymentIntentID string, amountPence int64, idempotencyKey string) error {
	params := &stripe.RefundCreateParams{PaymentIntent: stripe.String(paymentIntentID)}
	if amountPence > 0 {
		params.Amount = stripe.Int64(amountPence)
	}
	params.SetIdempotencyKey(idempotencyKey)
	_, err := c.sc.V1Refunds.Create(ctx, params)
	var se *stripe.Error
	if errors.As(err, &se) && se.Code == stripe.ErrorCodeChargeAlreadyRefunded {
		return nil
	}
	if err != nil {
		return sanitise("create refund", err)
	}
	return nil
}

// DisputeCustomer returns the customer whose charge is disputed, empty when the
// charge has none.
func (c *StripeClient) DisputeCustomer(ctx context.Context, disputeID string) (string, error) {
	params := &stripe.DisputeRetrieveParams{}
	params.AddExpand("charge")
	d, err := c.sc.V1Disputes.Retrieve(ctx, disputeID, params)
	if err != nil {
		return "", sanitise("fetch dispute", err)
	}
	if d.Charge == nil || d.Charge.Customer == nil {
		return "", nil
	}
	return d.Charge.Customer.ID, nil
}

// ChargeRefund returns the charge's PaymentIntent, empty when it has none, and
// whether the whole charge has been refunded.
func (c *StripeClient) ChargeRefund(ctx context.Context, chargeID string) (string, bool, error) {
	ch, err := c.sc.V1Charges.Retrieve(ctx, chargeID, nil)
	if err != nil {
		return "", false, sanitise("fetch charge", err)
	}
	var paymentIntentID string
	if ch.PaymentIntent != nil {
		paymentIntentID = ch.PaymentIntent.ID
	}
	return paymentIntentID, ch.Refunded, nil
}

func subscriptionFrom(s *stripe.Subscription) Subscription {
	out := Subscription{
		ID:                s.ID,
		UserID:            s.Metadata["user_id"],
		Status:            string(s.Status),
		Created:           unix(s.Created),
		CancelAt:          unix(s.CancelAt),
		CancelAtPeriodEnd: s.CancelAtPeriodEnd,
		HadTrial:          s.TrialStart != 0,
		EndedAt:           unix(s.EndedAt),
	}
	if s.CancellationDetails != nil {
		out.CancelComment = s.CancellationDetails.Comment
	}
	if s.Customer != nil {
		out.CustomerID = s.Customer.ID
	}
	if s.LatestInvoice != nil {
		out.LatestInvoiceID = s.LatestInvoice.ID
	}
	if s.Items != nil && len(s.Items.Data) > 0 {
		item := s.Items.Data[0]
		out.CurrentPeriodStart, out.CurrentPeriodEnd = unix(item.CurrentPeriodStart), unix(item.CurrentPeriodEnd)
		if item.Price != nil {
			out.PriceID = item.Price.ID
		}
	}
	return out
}

func unix(sec int64) time.Time {
	if sec == 0 {
		return time.Time{}
	}
	return time.Unix(sec, 0).UTC()
}

type webhookEvent struct {
	ID, Type, ObjectID string
}

// parseWebhook checks the Stripe-Signature header against the raw body. Only
// the event's type and object id are used, so an endpoint on another API
// version is accepted.
func parseWebhook(payload []byte, signature, secret string) (webhookEvent, error) {
	e, err := webhook.ConstructEventWithOptions(payload, signature, secret, webhook.ConstructEventOptions{
		Tolerance:                webhook.DefaultTolerance,
		IgnoreAPIVersionMismatch: true,
	})
	if err != nil {
		return webhookEvent{}, errors.New("billing: invalid stripe webhook")
	}
	out := webhookEvent{ID: e.ID, Type: string(e.Type)}
	if e.Data != nil {
		if id, ok := e.Data.Object["id"].(string); ok {
			out.ObjectID = id
		}
	}
	if out.ID == "" || out.Type == "" {
		return webhookEvent{}, errors.New("billing: invalid stripe webhook")
	}
	return out, nil
}
