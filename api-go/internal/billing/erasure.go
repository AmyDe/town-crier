package billing

import (
	"context"
	"errors"
	"fmt"

	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

var errNoStripeKey = errors.New("billing: the user has a stripe customer but STRIPE_SECRET_KEY is not set")

type customerCloser interface {
	CustomerSubscriptions(ctx context.Context, customerID string) ([]Subscription, error)
	CancelSubscription(ctx context.Context, id string) error
	DeleteCustomer(ctx context.Context, id string) error
}

type profileGetter interface {
	Get(ctx context.Context, userID string) (*profiles.UserProfile, error)
}

// Eraser removes a user from Stripe for account erasure.
type Eraser struct {
	stripe customerCloser
	users  profileGetter
}

// NewEraser returns an Eraser. A nil client makes erasing a user who has a
// Stripe customer fail.
func NewEraser(client customerCloser, users profileGetter) *Eraser {
	return &Eraser{stripe: client, users: users}
}

// NewEraserFromConfig returns an Eraser with a Stripe client whenever a secret
// key is set, so users can still be erased after billing is switched off.
func NewEraserFromConfig(cfg platform.Config, users profileGetter) *Eraser {
	key := cfg.StripeSecretKey.Expose()
	if key == "" {
		return NewEraser(nil, users)
	}
	return NewEraser(NewStripeClient(key, NewHTTPClient(), ""), users)
}

// EraseBilling cancels the user's subscriptions at once, without refund, and
// deletes their Stripe customer. It does nothing for a user with no customer,
// and is safe to repeat.
func (e *Eraser) EraseBilling(ctx context.Context, userID string) error {
	p, err := e.users.Get(ctx, userID)
	if errors.Is(err, profiles.ErrNotFound) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("load profile: %w", err)
	}
	if p.StripeCustomerID == nil {
		return nil
	}
	if e.stripe == nil {
		return errNoStripeKey
	}
	subs, err := e.stripe.CustomerSubscriptions(ctx, *p.StripeCustomerID)
	if errors.Is(err, ErrMissing) || errors.Is(err, ErrCustomerMissing) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, sub := range subs {
		if ended(sub) {
			continue
		}
		if err := e.stripe.CancelSubscription(ctx, sub.ID); err != nil {
			return err
		}
	}
	return e.stripe.DeleteCustomer(ctx, *p.StripeCustomerID)
}
