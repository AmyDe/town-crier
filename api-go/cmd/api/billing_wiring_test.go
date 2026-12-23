package main

import (
	"log/slog"
	"net/http"
	"testing"

	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
)

func TestBuildBilling_OffUnlessEnabledAndPrimary(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.DiscardHandler)
	primary := entitlements.NewService(nil, logger, nil)
	for name, cfg := range map[string]platform.Config{
		"disabled": {SubscriptionLedgerMode: platform.LedgerModePrimary},
		"shadow":   {SubscriptionLedgerMode: platform.LedgerModeShadow, StripeEnabled: true},
		"off":      {StripeEnabled: true},
	} {
		if buildBilling(cfg, primary, nil, nil, nil, logger) != nil {
			t.Errorf("%s: built billing", name)
		}
	}
	on := platform.Config{SubscriptionLedgerMode: platform.LedgerModePrimary, StripeEnabled: true}
	if buildBilling(on, primary, nil, nil, nil, logger) == nil {
		t.Error("enabled in primary mode built none")
	}
}

func TestAnonymousPatterns_IncludesOnlyTheStripeWebhookForBilling(t *testing.T) {
	t.Parallel()
	if _, ok := anonymousPatterns["POST /v1/webhooks/stripe"]; !ok {
		t.Error("the Stripe webhook must be anonymous")
	}
	for _, authed := range []string{"POST /v1/billing/checkout", "POST /v1/billing/portal", "GET /v1/billing/status"} {
		if _, ok := anonymousPatterns[authed]; ok {
			t.Errorf("%s must need a token", authed)
		}
	}
}

func TestRouter_BillingOff(t *testing.T) {
	t.Parallel()
	logger := slog.New(slog.DiscardHandler)
	h := newRouter(staticValidator{}, nil, nil, profiles.NoOpAuth0Client{}, profiles.CascadeDeleters{}, profiles.ExportReaders{}, nil, nil, nil, nil, nil, nil, testGeocodeClient(t), testDesignationClient(t), nil, nil, "", "", nil, nil, "", nil, nil, nil, 60, 60, pollingAdminDeps{}, nil, nil, nil, nil, webhookDeps{}, nil, logger)

	for path, want := range map[string]int{"/v1/webhooks/stripe": 503, "/v1/billing/checkout": 401, "/v1/billing/portal": 401} {
		if rec := serveReq(t, h, http.MethodPost, path, "", ""); rec.Code != want {
			t.Errorf("%s = %d, want %d", path, rec.Code, want)
		}
	}
}
