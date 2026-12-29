package main

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/billing"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/playbilling"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
	"github.com/AmyDe/town-crier/api-go/internal/worker"
)

const modePlayReconcile = "play-reconcile"

// googleRequestInterval holds the reconcile job to 5 Google requests a second.
const googleRequestInterval = 200 * time.Millisecond

// buildPlayReconcile returns nil, building no Google client, unless mode is
// play-reconcile and Play billing is on. web is nil when web billing is off.
func buildPlayReconcile(cfg platform.Config, mode string, st *stores, notifier *subscriptionevents.Notifier, web *billing.Service, logger *slog.Logger) worker.PlayReconcileRunner {
	if mode != modePlayReconcile || st.primary == nil || !cfg.PlayBillingEnabled() {
		return nil
	}
	paced := func() *http.Client { return playbilling.NewPacedHTTPClient(googleRequestInterval) }
	auth0 := buildAuth0Syncer(cfg, logger)
	var play *playbilling.Service
	// A nil *billing.Service must reach playbilling as a nil interface.
	if web == nil {
		play = playbilling.NewFromConfig(cfg, paced, st.primary, st.profile, st.profileAdmin, auth0, notifier, nil, logger)
	} else {
		play = playbilling.NewFromConfig(cfg, paced, st.primary, st.profile, st.profileAdmin, auth0, notifier, web, logger)
	}
	if play == nil {
		return nil
	}
	return playReconcileRunner{play: play, notifier: notifier}
}

// playReconcileRunner joins in-flight webhook deliveries before the job exits.
type playReconcileRunner struct {
	play     *playbilling.Service
	notifier deliveryWaiter
}

func (r playReconcileRunner) Run(ctx context.Context) (checked, failed, acknowledged int, err error) {
	defer r.notifier.Wait()
	return r.play.Reconcile(ctx)
}
