package billing

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/platform"
)

// NewFromConfig returns the Service cfg describes, or nil, building no Stripe
// client, when billing is off. l must be the primary ledger.
func NewFromConfig(cfg platform.Config, httpClient func() *http.Client, l ledger, users userStore, auth0 tierSync, notify notifier, logger *slog.Logger) *Service {
	if !cfg.BillingEnabled() {
		return nil
	}
	client := NewStripeClient(cfg.StripeSecretKey.Expose(), httpClient(), "")
	return NewService(client, l, users, auth0, notify, Config{
		Prices: Prices{
			PersonalMonthly: cfg.StripePricePersonalMonthly,
			ProMonthly:      cfg.StripePriceProMonthly,
			ProAnnual:       cfg.StripePriceProAnnual,
			ProLifetime:     cfg.StripePriceProLifetime,
		},
		WebhookSecret: cfg.StripeWebhookSecret.Expose(),
		WebBaseURL:    cfg.WebBaseURL,
	}, time.Now, logger)
}
