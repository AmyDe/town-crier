package main

import (
	"log/slog"

	"github.com/AmyDe/town-crier/api-go/internal/billing"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

// buildBilling returns nil, which leaves billing off and builds no Stripe
// client, unless cfg.BillingEnabled reports true.
func buildBilling(cfg platform.Config, primary *entitlements.Service, users *profiles.PostgresStore, auth0 profiles.Auth0Manager, notifier *subscriptionevents.Notifier, logger *slog.Logger) *billing.Service {
	return billing.NewFromConfig(cfg, billing.NewHTTPClient, primary, users, auth0, notifier, logger)
}
