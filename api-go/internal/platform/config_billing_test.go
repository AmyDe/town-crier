package platform

import (
	"strings"
	"testing"
)

var billingEnv = []string{
	"STRIPE_SECRET_KEY", "STRIPE_WEBHOOK_SECRET", "STRIPE_PRICE_PERSONAL_MONTHLY",
	"STRIPE_PRICE_PRO_MONTHLY", "STRIPE_PRICE_PRO_ANNUAL", "STRIPE_PRICE_PRO_LIFETIME", "WEB_BASE_URL",
}

func TestLoadConfig_Billing(t *testing.T) {
	t.Setenv("STRIPE_ENABLED", "true")
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_1")
	t.Setenv("STRIPE_WEBHOOK_SECRET", "whsec_1")
	t.Setenv("STRIPE_PRICE_PERSONAL_MONTHLY", "price_pm")
	t.Setenv("STRIPE_PRICE_PRO_MONTHLY", "price_prom")
	t.Setenv("STRIPE_PRICE_PRO_ANNUAL", "price_proa")
	t.Setenv("STRIPE_PRICE_PRO_LIFETIME", "price_prol")
	t.Setenv("WEB_BASE_URL", "https://example.test/")
	t.Setenv("SUBSCRIPTION_LEDGER_MODE", "shadow")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	got := []string{
		cfg.StripeSecretKey.Expose(), cfg.StripeWebhookSecret.Expose(), cfg.StripePricePersonalMonthly,
		cfg.StripePriceProMonthly, cfg.StripePriceProAnnual, cfg.StripePriceProLifetime, cfg.WebBaseURL,
	}
	want := "sk_test_1 whsec_1 price_pm price_prom price_proa price_prol https://example.test"
	if !cfg.StripeEnabled || strings.Join(got, " ") != want {
		t.Errorf("enabled = %v, values = %v", cfg.StripeEnabled, got)
	}
	if cfg.BillingEnabled() {
		t.Error("BillingEnabled in shadow mode")
	}
}

func TestLoadConfig_StripeEnabledWithoutValuesStartsOutsidePrimary(t *testing.T) {
	t.Setenv("STRIPE_ENABLED", "true")
	for _, name := range billingEnv {
		t.Setenv(name, "")
	}
	t.Setenv("SUBSCRIPTION_LEDGER_MODE", "off")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("LoadConfig: %v", err)
	}
	if cfg.BillingEnabled() {
		t.Error("BillingEnabled with the ledger off")
	}
}

func completeBillingConfig() Config {
	return Config{
		SubscriptionLedgerMode:     LedgerModePrimary,
		StripeEnabled:              true,
		StripeSecretKey:            NewSecret("sk"),
		StripeWebhookSecret:        NewSecret("whsec"),
		StripePricePersonalMonthly: "a",
		StripePriceProMonthly:      "b",
		StripePriceProAnnual:       "c",
		StripePriceProLifetime:     "d",
		WebBaseURL:                 "https://example.test",
	}
}

func TestConfig_ValidateBilling(t *testing.T) {
	t.Parallel()
	missingAll := completeBillingConfig()
	missingAll.StripeSecretKey, missingAll.StripeWebhookSecret = NewSecret(""), NewSecret("")
	missingAll.StripePricePersonalMonthly, missingAll.StripePriceProMonthly = "", ""
	missingAll.StripePriceProAnnual, missingAll.StripePriceProLifetime = "", ""
	missingAll.WebBaseURL = ""
	missingOne := completeBillingConfig()
	missingOne.StripePriceProAnnual = ""
	disabled := missingAll
	disabled.StripeEnabled = false

	tests := []struct {
		name    string
		cfg     Config
		enabled bool
		missing []string
	}{
		{"complete", completeBillingConfig(), true, nil},
		{"all missing", missingAll, true, billingEnv},
		{"one missing", missingOne, true, []string{"STRIPE_PRICE_PRO_ANNUAL"}},
		{"disabled", disabled, false, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := tc.cfg.BillingEnabled(); got != tc.enabled {
				t.Errorf("BillingEnabled = %v, want %v", got, tc.enabled)
			}
			err := tc.cfg.validateBilling()
			if len(tc.missing) == 0 {
				if err != nil {
					t.Fatalf("validateBilling: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("validateBilling: want an error")
			}
			for _, name := range billingEnv {
				want := false
				for _, m := range tc.missing {
					want = want || m == name
				}
				if got := strings.Contains(err.Error(), name); got != want {
					t.Errorf("error names %s = %v, want %v: %v", name, got, want, err)
				}
			}
		})
	}
}
