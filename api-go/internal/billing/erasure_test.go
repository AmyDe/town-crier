package billing

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
)

func erasable(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	customer := "cus_1"
	f.users.profile.StripeCustomerID = &customer
	f.stripe.subs["sub_1"] = sub("sub_1", testPrices.ProMonthly, "active")
	f.stripe.subs["sub_2"] = sub("sub_2", testPrices.ProMonthly, "past_due")
	f.stripe.subs["sub_old"] = sub("sub_old", testPrices.ProMonthly, "canceled")
	return f
}

func TestEraser_CancelsWithoutRefundThenDeletesTheCustomer(t *testing.T) {
	t.Parallel()
	f := erasable(t)

	if err := NewEraser(f.stripe, f.users).EraseBilling(context.Background(), userID); err != nil {
		t.Fatal(err)
	}

	want := []string{"cancel sub_1", "cancel sub_2", "delete customer cus_1"}
	got := slices.DeleteFunc(slices.Clone(f.stripe.calls), func(c string) bool { return c[0] == 'f' })
	if !slices.Equal(got, want) {
		t.Errorf("calls = %v, want %v", got, want)
	}
}

func TestEraser_AFailureAbortsSoTheAccountStaysRetryable(t *testing.T) {
	t.Parallel()
	for _, step := range []string{"cancel", "delete"} {
		f := erasable(t)
		f.stripe.failOn = map[string]error{step: errors.New("stripe down")}
		if err := NewEraser(f.stripe, f.users).EraseBilling(context.Background(), userID); err == nil {
			t.Errorf("%s: want an error", step)
		}
	}
}

func TestEraser_WithoutAKey(t *testing.T) {
	t.Parallel()
	f := erasable(t)
	eraser := NewEraser(nil, f.users)
	if err := eraser.EraseBilling(context.Background(), userID); err == nil {
		t.Error("a stripe customer without a key must fail")
	}
	f.users.profile.StripeCustomerID = nil
	if err := eraser.EraseBilling(context.Background(), userID); err != nil {
		t.Errorf("no customer: %v", err)
	}
	if err := eraser.EraseBilling(context.Background(), "gone"); err != nil {
		t.Errorf("no profile: %v", err)
	}
}

func TestWebhook_AfterErasureKeepsNoUserID(t *testing.T) {
	t.Parallel()
	f := erasable(t)
	f.users.profile = nil

	if code := f.deliver(t, "evt_1", eventSubscriptionDeleted, "sub_1"); code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}

	if len(f.ledger.grants) != 0 || len(f.ledger.events) != 1 {
		t.Fatalf("grants = %v, events = %v", f.ledger.grants, f.eventTypes())
	}
	e := f.ledger.events[0]
	if e.Outcome != entitlements.OutcomeNoUser || e.UserID != "" || e.GrantExternalID != "" {
		t.Errorf("event = %+v", e)
	}
}
