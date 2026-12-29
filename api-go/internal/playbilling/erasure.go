package playbilling

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
)

var errNoPlayCredentials = errors.New("playbilling: the user has a google play subscription but PLAY_PACKAGE_NAME and PLAY_SERVICE_ACCOUNT_JSON are not set")

type subscriptionCanceller interface {
	Subscription(ctx context.Context, token string) (Subscription, error)
	CancelSubscription(ctx context.Context, token string, how CancellationType) error
}

type grantReader interface {
	Grants(ctx context.Context, userID string) ([]entitlements.Grant, error)
}

// Eraser stops Google Play billing for account erasure.
type Eraser struct {
	// client is called only when a subscription needs cancelling.
	client func() (subscriptionCanceller, error)
	grants grantReader
}

// NewEraser returns an Eraser that reads the user's grants from grants.
func NewEraser(client subscriptionCanceller, grants grantReader) *Eraser {
	return &Eraser{grants: grants, client: func() (subscriptionCanceller, error) { return client, nil }}
}

// NewEraserFromConfig returns an Eraser that uses the Play credentials whether
// or not Play billing is on, so users can still be erased after it is switched
// off. Missing or unusable credentials fail only a user who needs them.
func NewEraserFromConfig(cfg platform.Config, grants grantReader) *Eraser {
	return &Eraser{grants: grants, client: sync.OnceValues(func() (subscriptionCanceller, error) {
		key := cfg.PlayServiceAccountJSON.Expose()
		if cfg.PlayPackageName == "" || key == "" {
			return nil, errNoPlayCredentials
		}
		client, err := NewClient(cfg.PlayPackageName, []byte(key), NewHTTPClient(), "", time.Now)
		if err != nil {
			return nil, err
		}
		return client, nil
	})}
}

// EraseBilling cancels every Google Play subscription of the user's that can
// still charge, without refund and so that it cannot be restored. A lifetime
// purchase needs nothing. It succeeds for a user with none and is safe to
// repeat.
func (e *Eraser) EraseBilling(ctx context.Context, userID string) error {
	grants, err := e.grants.Grants(ctx, userID)
	if err != nil {
		return fmt.Errorf("list grants: %w", err)
	}
	for _, g := range grants {
		live := g.Status == entitlements.StatusActive || g.Status == entitlements.StatusGrace
		if g.Source != entitlements.SourceGoogle || (!live && !g.AutoRenew) {
			continue
		}
		client, err := e.client()
		if err != nil {
			return err
		}
		if err := stopPayments(ctx, client, g.ExternalID); err != nil {
			return fmt.Errorf("cancel google play subscription: %w", err)
		}
	}
	return nil
}

// stopPayments succeeds when the subscription is cancelled, or Google shows
// that it was already over. Its refusal codes are not documented, so the state
// decides.
func stopPayments(ctx context.Context, client subscriptionCanceller, token string) error {
	cancelErr := client.CancelSubscription(ctx, token, CancelStopPayments)
	if cancelErr == nil || errors.Is(cancelErr, ErrMissing) {
		return nil
	}
	if !errors.Is(cancelErr, ErrRejected) {
		return cancelErr
	}
	sub, err := client.Subscription(ctx, token)
	switch {
	case errors.Is(err, ErrMissing):
		return nil
	case err != nil:
		return err
	}
	switch sub.State {
	case stateCanceled, stateExpired, statePurchaseCanceled:
		return nil
	}
	return cancelErr
}
