package main

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/billing"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptions"
)

const (
	modeStripeReconcile   = "stripe-reconcile"
	modeAppStoreReconcile = "appstore-reconcile"
)

// stripeRequestInterval holds the reconcile jobs to 5 Stripe requests a second.
const stripeRequestInterval = 200 * time.Millisecond

// buildWorkerBilling returns nil, building no Stripe client, unless billing is
// on and mode is one that moves money. play-reconcile moves it only with Play
// billing on.
func buildWorkerBilling(cfg platform.Config, mode string, st *stores, notifier *subscriptionevents.Notifier, logger *slog.Logger) *billing.Service {
	playing := mode == modePlayReconcile && cfg.PlayBillingEnabled()
	if st.primary == nil || (mode != modeStripeReconcile && mode != modeAppStoreReconcile && !playing) {
		return nil
	}
	paced := func() *http.Client { return billing.NewPacedHTTPClient(stripeRequestInterval) }
	return billing.NewFromConfig(cfg, paced, st.primary, st.profile, buildAuth0Syncer(cfg, logger), notifier, logger)
}

// appleOptions makes an App Store write settle any overlapping Stripe
// subscription.
func appleOptions(b *billing.Service) []subscriptions.Option {
	if b == nil {
		return nil
	}
	return []subscriptions.Option{subscriptions.WithAppleActivationHook(b.AppleActivated)}
}

type reconcileCycle interface {
	Run(ctx context.Context) (scanned, gaps, applied int, err error)
}

// appStoreReconcileRunner joins in-flight webhook deliveries before the job
// exits.
type appStoreReconcileRunner struct {
	cycle    reconcileCycle
	notifier deliveryWaiter
}

func (r appStoreReconcileRunner) Run(ctx context.Context) (int, int, int, error) {
	defer r.notifier.Wait()
	return r.cycle.Run(ctx)
}

type stripeReconcileRunner struct {
	billing  *billing.Service
	notifier deliveryWaiter
}

func (r stripeReconcileRunner) Run(ctx context.Context) (checked, failed int, err error) {
	defer r.notifier.Wait()
	return r.billing.Reconcile(ctx)
}
