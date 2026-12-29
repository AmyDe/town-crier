package main

import (
	"log/slog"

	"github.com/AmyDe/town-crier/api-go/internal/billing"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/playbilling"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

// buildPlayBilling returns nil, which leaves Play billing off and builds no
// Google client, unless cfg.PlayBillingEnabled reports true. web is nil when
// web billing is off.
func buildPlayBilling(cfg platform.Config, primary *entitlements.Service, users *profiles.PostgresStore, tokens *profiles.PostgresAdminStore, auth0 profiles.Auth0Manager, notifier *subscriptionevents.Notifier, web *billing.Service, logger *slog.Logger) *playbilling.Service {
	// A nil *billing.Service must reach playbilling as a nil interface.
	if web == nil {
		return playbilling.NewFromConfig(cfg, playbilling.NewHTTPClient, primary, users, tokens, auth0, notifier, nil, logger)
	}
	return playbilling.NewFromConfig(cfg, playbilling.NewHTTPClient, primary, users, tokens, auth0, notifier, web, logger)
}
