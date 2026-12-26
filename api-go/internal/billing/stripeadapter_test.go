package billing

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	stripe "github.com/stripe/stripe-go/v87"
)

func TestAPIVersionMatchesTheSDK(t *testing.T) {
	t.Parallel()
	if stripe.APIVersion != APIVersion {
		t.Fatalf("SDK API version is %q, billing is written against %q", stripe.APIVersion, APIVersion)
	}
}

type stubRequest struct {
	method, path, idempotencyKey string
	form                         url.Values
}

type stripeStub struct {
	mu       sync.Mutex
	requests []stubRequest
	replies  map[string]stubReply
}

type stubReply struct {
	status int
	body   string
}

func newStripeStub(t *testing.T, replies map[string]stubReply) (*StripeClient, *stripeStub) {
	t.Helper()
	stub := &stripeStub{replies: replies}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, _ := url.ParseQuery(string(body))
		if r.Method == http.MethodGet {
			form = r.URL.Query()
		}
		stub.mu.Lock()
		stub.requests = append(stub.requests, stubRequest{r.Method, r.URL.Path, r.Header.Get("Idempotency-Key"), form})
		stub.mu.Unlock()
		reply, ok := stub.replies[r.Method+" "+r.URL.Path]
		if !ok {
			reply = stubReply{http.StatusNotFound, `{"error":{"type":"invalid_request_error","code":"resource_missing"}}`}
		}
		if reply.status != 0 {
			w.WriteHeader(reply.status)
		}
		_, _ = io.WriteString(w, reply.body)
	}))
	t.Cleanup(srv.Close)
	return NewStripeClient("sk_test_x", srv.Client(), srv.URL), stub
}

func (s *stripeStub) last(t *testing.T) stubRequest {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.requests) == 0 {
		t.Fatal("no request was sent")
	}
	return s.requests[len(s.requests)-1]
}

func assertForm(t *testing.T, form url.Values, want map[string]string) {
	t.Helper()
	for k, v := range want {
		if got := form.Get(k); got != v {
			t.Errorf("param %s = %q, want %q", k, got, v)
		}
	}
}

func TestStripeClient_CreateCheckoutSession(t *testing.T) {
	t.Parallel()
	client, stub := newStripeStub(t, map[string]stubReply{
		"POST /v1/checkout/sessions": {body: `{"id":"cs_1","url":"https://checkout.example/cs_1"}`},
	})
	params := SessionParams{CustomerID: "cus_1", UserID: "u1", Plan: PlanProMonthly, PriceID: "price_pm",
		TrialDays: 7, SuccessURL: "https://web/s", CancelURL: "https://web/c", TermsURL: "https://web/legal/terms"}

	id, u, err := client.CreateCheckoutSession(context.Background(), params, "key-1")

	if err != nil || id != "cs_1" || u != "https://checkout.example/cs_1" {
		t.Fatalf("got %q %q %v", id, u, err)
	}
	req := stub.last(t)
	if req.idempotencyKey != "key-1" {
		t.Errorf("idempotency key = %q", req.idempotencyKey)
	}
	assertForm(t, req.form, map[string]string{
		"mode":                                              "subscription",
		"customer":                                          "cus_1",
		"client_reference_id":                               "u1",
		"currency":                                          "gbp",
		"metadata[user_id]":                                 "u1",
		"metadata[plan]":                                    PlanProMonthly,
		"subscription_data[metadata][user_id]":              "u1",
		"subscription_data[metadata][plan]":                 PlanProMonthly,
		"subscription_data[trial_period_days]":              "7",
		"allowed_payment_method_types[0]":                   "card",
		"line_items[0][price]":                              "price_pm",
		"line_items[0][quantity]":                           "1",
		"consent_collection[terms_of_service]":              "required",
		"custom_text[terms_of_service_acceptance][message]": "I agree to the [Terms](https://web/legal/terms), which explain how to cancel and get a refund. I want access to start now.",
		"success_url":                                       "https://web/s",
		"cancel_url":                                        "https://web/c",
		"allow_promotion_codes":                             "",
		"automatic_tax[enabled]":                            "",
	})

	params.Lifetime, params.TrialDays = true, 0
	if _, _, err := client.CreateCheckoutSession(context.Background(), params, "key-2"); err != nil {
		t.Fatal(err)
	}
	assertForm(t, stub.last(t).form, map[string]string{
		"mode":                                              "payment",
		"payment_intent_data[metadata][user_id]":            "u1",
		"subscription_data[metadata][user_id]":              "",
		"custom_text[terms_of_service_acceptance][message]": "I agree to the [Terms](https://web/legal/terms). I want access to start now, and I understand that I lose my 14-day right to cancel once it starts.",
	})
}

func TestStripeClient_CreateCustomerSendsEmailAndUserIDOnly(t *testing.T) {
	t.Parallel()
	client, stub := newStripeStub(t, map[string]stubReply{"POST /v1/customers": {body: `{"id":"cus_1"}`}})

	id, err := client.CreateCustomer(context.Background(), "u1", "a@example.com", "key")

	req := stub.last(t)
	if err != nil || id != "cus_1" || req.idempotencyKey != "key" || len(req.form) != 2 {
		t.Fatalf("got %q %v, request %+v", id, err, req)
	}
	assertForm(t, req.form, map[string]string{"email": "a@example.com", "metadata[user_id]": "u1"})
}

func TestStripeClient_Fetches(t *testing.T) {
	t.Parallel()
	client, stub := newStripeStub(t, map[string]stubReply{
		"GET /v1/checkout/sessions/cs_1": {body: `{"id":"cs_1","mode":"subscription","payment_status":"paid","created":100,
			"metadata":{"user_id":"u1","plan":"pro_monthly"},"customer":"cus_1",
			"subscription":{"id":"sub_1","default_payment_method":{"id":"pm_1","type":"card","card":{"country":"GB"}}}}`},
		"GET /v1/subscriptions/sub_1": {body: `{"id":"sub_1","status":"past_due","customer":"cus_1","metadata":{"user_id":"u1"},
			"latest_invoice":"in_1","trial_start":5,"cancel_at":900,"created":10,
			"items":{"data":[{"current_period_start":200,"current_period_end":300,"price":{"id":"price_pm"}}]}}`},
		"GET /v1/disputes/dp_1":    {body: `{"id":"dp_1","charge":{"id":"ch_1","customer":"cus_1"}}`},
		"GET /v1/invoice_payments": {body: `{"object":"list","data":[{"id":"inpay_1","payment":{"type":"payment_intent","payment_intent":"pi_1"}}],"has_more":false}`},
	})
	ctx := context.Background()

	s, err := client.CheckoutSession(ctx, "cs_1")
	if err != nil || s.CardCountry != "GB" || s.SubscriptionID != "sub_1" || s.UserID != "u1" || s.CustomerID != "cus_1" {
		t.Fatalf("session = %+v, %v", s, err)
	}
	if req := stub.last(t); !strings.Contains(req.form.Encode(), "subscription.default_payment_method") {
		t.Errorf("expand not requested: %v", req.form)
	}
	sub, err := client.Subscription(ctx, "sub_1")
	if err != nil || sub.PriceID != "price_pm" || sub.CurrentPeriodStart.Unix() != 200 || sub.CurrentPeriodEnd.Unix() != 300 ||
		sub.CancelAt.Unix() != 900 || !sub.HadTrial || sub.LatestInvoiceID != "in_1" || sub.renewing() {
		t.Fatalf("subscription = %+v, %v", sub, err)
	}
	if customer, err := client.DisputeCustomer(ctx, "dp_1"); err != nil || customer != "cus_1" {
		t.Fatalf("dispute customer = %q, %v", customer, err)
	}
	pis, err := client.PaidPaymentIntents(ctx, "in_1")
	if err != nil || len(pis) != 1 || pis[0] != "pi_1" {
		t.Fatalf("payment intents = %v, %v", pis, err)
	}
	assertForm(t, stub.last(t).form, map[string]string{"invoice": "in_1", "status": "paid"})
}

func TestStripeClient_ScheduledPrice(t *testing.T) {
	t.Parallel()
	body := func(schedule string) stubReply {
		return stubReply{body: `{"id":"sub_1","items":{"data":[{"price":{"id":"price_m"}}]},"schedule":` + schedule + `}`}
	}
	const now = `{"start_date":100,"end_date":200,"items":[{"price":"price_m"}]}`
	for name, tc := range map[string]struct {
		schedule string
		want     ScheduledPrice
	}{
		"no schedule": {"null", ScheduledPrice{}},
		"next phase changes the price": {
			`{"current_phase":{"start_date":100,"end_date":200},"phases":[` + now + `,{"start_date":200,"end_date":300,"items":[{"price":"price_p"}]}]}`,
			ScheduledPrice{PriceID: "price_p", StartsAt: unix(200)}},
		"next phase keeps the price": {
			`{"current_phase":{"start_date":100,"end_date":200},"phases":[` + now + `,{"start_date":200,"end_date":300,"items":[{"price":"price_m"}]}]}`,
			ScheduledPrice{}},
		"a past phase": {
			`{"current_phase":{"start_date":100,"end_date":200},"phases":[{"start_date":50,"end_date":100,"items":[{"price":"price_a"}]},` + now + `]}`,
			ScheduledPrice{}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			client, stub := newStripeStub(t, map[string]stubReply{"GET /v1/subscriptions/sub_1": body(tc.schedule)})

			got, err := client.ScheduledPrice(context.Background(), "sub_1")

			if err != nil || got != tc.want {
				t.Errorf("got %+v %v, want %+v", got, err, tc.want)
			}
			assertForm(t, stub.last(t).form, map[string]string{"expand[0]": "schedule"})
		})
	}
}

func TestStripeClient_ChargeRefund(t *testing.T) {
	t.Parallel()
	client, _ := newStripeStub(t, map[string]stubReply{
		"GET /v1/charges/ch_full": {body: `{"id":"ch_full","refunded":true,"payment_intent":"pi_1"}`},
		"GET /v1/charges/ch_part": {body: `{"id":"ch_part","refunded":false,"amount_refunded":100,"payment_intent":"pi_2"}`},
		"GET /v1/charges/ch_bare": {body: `{"id":"ch_bare","refunded":true,"payment_intent":null}`},
	})
	for id, want := range map[string]struct {
		pi   string
		full bool
	}{"ch_full": {"pi_1", true}, "ch_part": {"pi_2", false}, "ch_bare": {"", true}} {
		pi, full, err := client.ChargeRefund(context.Background(), id)
		if err != nil || pi != want.pi || full != want.full {
			t.Errorf("%s = %q %t %v", id, pi, full, err)
		}
	}
	if _, _, err := client.ChargeRefund(context.Background(), "ch_gone"); !errors.Is(err, ErrMissing) {
		t.Errorf("err = %v", err)
	}
}

func TestStripeClient_CancelAndRefundAreRepeatable(t *testing.T) {
	t.Parallel()
	invalid := `{"error":{"type":"invalid_request_error","message":"sub_1 is canceled"}}`
	client, stub := newStripeStub(t, map[string]stubReply{
		"DELETE /v1/subscriptions/sub_1": {http.StatusBadRequest, invalid},
		"GET /v1/subscriptions/sub_1":    {body: `{"id":"sub_1","status":"canceled"}`},
		"POST /v1/refunds": {http.StatusBadRequest,
			`{"error":{"type":"invalid_request_error","code":"charge_already_refunded"}}`},
	})
	ctx := context.Background()

	if err := client.CancelSubscription(ctx, "sub_1"); err != nil {
		t.Errorf("cancel: %v", err)
	}
	if err := client.Refund(ctx, "pi_1", 0, "refund-key"); err != nil {
		t.Errorf("refund: %v", err)
	}
	req := stub.last(t)
	if req.idempotencyKey != "refund-key" || req.form.Has("amount") {
		t.Errorf("request = %+v", req)
	}
	if err := client.CancelSubscription(ctx, "sub_gone"); err != nil {
		t.Errorf("cancel of a missing subscription: %v", err)
	}
}

func TestStripeClient_ErrorsCarryNoStripeText(t *testing.T) {
	t.Parallel()
	client, _ := newStripeStub(t, map[string]stubReply{
		"POST /v1/customers": {http.StatusBadRequest,
			`{"error":{"type":"invalid_request_error","message":"Invalid email: a@example.com"}}`},
		"POST /v1/billing_portal/sessions": {http.StatusBadRequest,
			`{"error":{"type":"invalid_request_error","code":"resource_missing","param":"customer","message":"No such customer: cus_9"}}`},
	})
	ctx := context.Background()

	_, err := client.CreateCustomer(ctx, "u1", "a@example.com", "k")
	var apiErr *APIError
	if !errors.As(err, &apiErr) || strings.Contains(err.Error(), "example.com") {
		t.Errorf("err = %v", err)
	}
	if _, err := client.CreatePortalSession(ctx, "cus_9", "https://web"); !errors.Is(err, ErrCustomerMissing) || strings.Contains(err.Error(), "cus_9") {
		t.Errorf("err = %v", err)
	}
	if _, err := client.Subscription(ctx, "sub_gone"); !errors.Is(err, ErrMissing) {
		t.Errorf("err = %v", err)
	}
}

func TestRedactStripeURL(t *testing.T) {
	t.Parallel()
	for in, want := range map[string]string{
		"https://api.stripe.com/v1/subscriptions/sub_1":          "https://api.stripe.com/v1/subscriptions",
		"https://api.stripe.com/v1/subscriptions?customer=cus_1": "https://api.stripe.com/v1/subscriptions",
	} {
		r := httptest.NewRequestWithContext(context.Background(), http.MethodGet, in, nil)
		if got := redactStripeURL(r); got != want {
			t.Errorf("redact(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestStripeClient_CancelWithCommentRecordsWhy(t *testing.T) {
	t.Parallel()
	client, stub := newStripeStub(t, map[string]stubReply{
		"DELETE /v1/subscriptions/sub_1": {body: `{"id":"sub_1","status":"canceled"}`},
	})
	if err := client.CancelWithComment(context.Background(), "sub_1", "tc:overlap_apple"); err != nil {
		t.Fatal(err)
	}
	commented := stub.last(t)
	if err := client.CancelSubscription(context.Background(), "sub_1"); err != nil {
		t.Fatal(err)
	}
	if commented.idempotencyKey == stub.last(t).idempotencyKey {
		t.Error("different params must not share an idempotency key")
	}
}

func TestStripeClient_SubscriptionReportsHowItEnded(t *testing.T) {
	t.Parallel()
	client, _ := newStripeStub(t, map[string]stubReply{
		"GET /v1/subscriptions/sub_1": {body: `{"id":"sub_1","status":"canceled","ended_at":1798000000,"cancellation_details":{"comment":"tc:overlap_apple"}}`},
	})
	got, err := client.Subscription(context.Background(), "sub_1")
	if err != nil {
		t.Fatal(err)
	}
	if got.EndedAt.Unix() != 1798000000 || got.CancelComment != "tc:overlap_apple" {
		t.Errorf("ended = %v, comment = %q", got.EndedAt, got.CancelComment)
	}
}

func TestStripeClient_InvoiceTakesTheLatestLinePeriod(t *testing.T) {
	t.Parallel()
	client, _ := newStripeStub(t, map[string]stubReply{
		"GET /v1/invoices/in_1": {body: `{"id":"in_1","amount_paid":499,"period_start":1,"period_end":2,"lines":{"object":"list","data":[
			{"period":{"start":100,"end":200}},{"period":{"start":300,"end":400}}]}}`},
	})
	got, err := client.Invoice(context.Background(), "in_1")
	if err != nil {
		t.Fatal(err)
	}
	if got.AmountPaid != 499 || got.PeriodStart.Unix() != 300 || got.PeriodEnd.Unix() != 400 {
		t.Errorf("invoice = %+v", got)
	}
}

func TestStripeClient_RefundedPenceSkipsRefundsThatReturnedNothing(t *testing.T) {
	t.Parallel()
	client, stub := newStripeStub(t, map[string]stubReply{
		"GET /v1/refunds": {body: `{"object":"list","has_more":false,"data":[
			{"id":"re_1","amount":100,"status":"succeeded"},{"id":"re_2","amount":50,"status":"pending"},
			{"id":"re_3","amount":900,"status":"failed"},{"id":"re_4","amount":900,"status":"canceled"}]}`},
	})
	got, err := client.RefundedPence(context.Background(), "pi_1")
	if err != nil || got != 150 {
		t.Fatalf("refunded = %d, err = %v", got, err)
	}
	assertForm(t, stub.last(t).form, map[string]string{"payment_intent": "pi_1"})
}

func TestStripeClient_DeleteCustomerToleratesAMissingOne(t *testing.T) {
	t.Parallel()
	client, _ := newStripeStub(t, map[string]stubReply{})
	if err := client.DeleteCustomer(context.Background(), "cus_gone"); err != nil {
		t.Fatalf("missing customer: %v", err)
	}
	failing, _ := newStripeStub(t, map[string]stubReply{
		"DELETE /v1/customers/cus_1": {status: http.StatusBadRequest, body: `{"error":{"type":"invalid_request_error"}}`},
	})
	if err := failing.DeleteCustomer(context.Background(), "cus_1"); err == nil {
		t.Fatal("want an error")
	}
}
