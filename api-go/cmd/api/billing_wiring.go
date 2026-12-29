package main

import (
	"log/slog"

	"github.com/AmyDe/town-crier/api-go/internal/billing"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/erasure"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/playbilling"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
)

// billingErasers stops billing at every provider that can still charge the user,
// for account erasure. It does not depend on billing being switched on.
func billingErasers(cfg platform.Config, users *profiles.PostgresStore, grants *entitlements.Service) erasure.BillingEraser {
	return erasure.BillingErasers(billing.NewEraserFromConfig(cfg, users), playbilling.NewEraserFromConfig(cfg, grants))
}

// buildBilling returns nil, which leaves billing off and builds no Stripe
// client, unless cfg.BillingEnabled reports true.
func buildBilling(cfg platform.Config, primary *entitlements.Service, users *profiles.PostgresStore, auth0 profiles.Auth0Manager, notifier *subscriptionevents.Notifier, logger *slog.Logger) *billing.Service {
	return billing.NewFromConfig(cfg, billing.NewHTTPClient, primary, users, auth0, notifier, logger)
}
