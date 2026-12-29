package main

import (
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/pulumi/pulumi-azure-native-sdk/app/v3"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

var stripeConfigKeys = []string{
	"stripeSecretKey",
	"stripeWebhookSecret",
	"stripePricePersonalMonthly",
	"stripePriceProMonthly",
	"stripePriceProAnnual",
	"stripePriceProLifetime",
}

var fullStripeEnv = []string{
	"STRIPE_ENABLED",
	"STRIPE_PRICE_PERSONAL_MONTHLY",
	"STRIPE_PRICE_PRO_ANNUAL",
	"STRIPE_PRICE_PRO_LIFETIME",
	"STRIPE_PRICE_PRO_MONTHLY",
	"STRIPE_SECRET_KEY",
	"STRIPE_WEBHOOK_SECRET",
	"WEB_BASE_URL",
}

var allWorkerModes = []string{
	"poll", "digest", "hourly-digest", "dormant-cleanup", "subscription-sweep", "appstore-reconcile",
	"stripe-reconcile", "play-reconcile", "pg-purge", "pg-backup", "seo-catalog", "application-locations-load",
	"application-locations-reconcile", "application-locations-reconcile-all", "subscription-ledger-backfill",
}

func testStripeSettings(enabled bool) stripeSettings {
	key := pulumi.String("key").ToStringOutput()
	webhook := pulumi.String("webhook").ToStringOutput()
	return stripeSettings{
		enabled:              enabled,
		secretKey:            &key,
		webhookSecret:        &webhook,
		pricePersonalMonthly: "price_personal",
		priceProMonthly:      "price_pro_month",
		priceProAnnual:       "price_pro_year",
		priceProLifetime:     "price_pro_life",
		webBaseURL:           "https://example.test",
	}
}

func envByName(vars app.EnvironmentVarArray) map[string]app.EnvironmentVarArgs {
	out := map[string]app.EnvironmentVarArgs{}
	for _, in := range vars {
		if v, ok := in.(app.EnvironmentVarArgs); ok {
			out[string(v.Name.(pulumi.String))] = v
		}
	}
	return out
}

func billingEnvNames(vars app.EnvironmentVarArray) []string {
	var names []string
	for name := range envByName(vars) {
		if strings.HasPrefix(name, "STRIPE_") || name == "WEB_BASE_URL" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func secretNames(secrets app.SecretArray) map[string]bool {
	out := map[string]bool{}
	for _, in := range secrets {
		if s, ok := in.(*app.SecretArgs); ok {
			out[string(s.Name.(pulumi.String))] = true
		}
	}
	return out
}

func TestCheckStripeConfig(t *testing.T) {
	t.Parallel()

	all := map[string]string{}
	for _, k := range stripeConfigKeys {
		all[k] = "set"
	}

	t.Run("disabled needs nothing", func(t *testing.T) {
		t.Parallel()
		if err := checkStripeConfig(false, func(string) string { return "" }); err != nil {
			t.Errorf("err = %v, want nil", err)
		}
	})
	t.Run("enabled and complete", func(t *testing.T) {
		t.Parallel()
		if err := checkStripeConfig(true, func(k string) string { return all[k] }); err != nil {
			t.Errorf("err = %v, want nil", err)
		}
	})
	t.Run("enabled names every missing key", func(t *testing.T) {
		t.Parallel()
		err := checkStripeConfig(true, func(string) string { return "" })
		if err == nil {
			t.Fatal("err = nil, want missing keys")
		}
		for _, k := range stripeConfigKeys {
			if !strings.Contains(err.Error(), k) {
				t.Errorf("error %q does not name %s", err, k)
			}
		}
	})
	t.Run("enabled names only the missing key", func(t *testing.T) {
		t.Parallel()
		err := checkStripeConfig(true, func(k string) string {
			if k == "stripePriceProAnnual" {
				return ""
			}
			return "set"
		})
		if err == nil || !strings.Contains(err.Error(), "stripePriceProAnnual") {
			t.Fatalf("err = %v, want it to name stripePriceProAnnual", err)
		}
		if strings.Contains(err.Error(), "stripeSecretKey") {
			t.Errorf("error %q names a key that is set", err)
		}
	})
}

func TestStripeSettings_UnsetEmitsNothing(t *testing.T) {
	t.Parallel()
	s := stripeSettings{webBaseURL: "https://example.test"}
	if got := s.envVars(); len(got) != 0 {
		t.Errorf("env = %v, want none", got)
	}
	if got := s.secrets(); len(got) != 0 {
		t.Errorf("secrets = %v, want none", got)
	}
}

func TestAddGoWorkerEnv_StripeSpread(t *testing.T) {
	t.Parallel()

	for _, enabled := range []bool{false, true} {
		for _, mode := range allWorkerModes {
			want := []string(nil)
			switch {
			case mode == "dormant-cleanup":
				want = []string{"STRIPE_SECRET_KEY"}
			case mode == "stripe-reconcile" && enabled:
				want = fullStripeEnv
			case mode == "stripe-reconcile":
				want = slices.DeleteFunc(slices.Clone(fullStripeEnv), func(n string) bool {
					return n == "STRIPE_ENABLED" || n == "WEB_BASE_URL"
				})
			case mode == "appstore-reconcile" && enabled:
				want = fullStripeEnv
			}
			ec := envContext{env: "prod", stripe: testStripeSettings(enabled)}
			if got := billingEnvNames(addGoWorkerEnv(nil, ec, mode)); !slices.Equal(got, want) {
				t.Errorf("enabled=%v %s billing env = %v, want %v", enabled, mode, got, want)
			}
		}
	}
}

func TestAddGoWorkerEnv_Auth0AndOwnerWebhooks(t *testing.T) {
	t.Parallel()
	hooks := pulumi.String("[]").ToStringOutput()

	for _, enabled := range []bool{false, true} {
		for _, mode := range allWorkerModes {
			reconcilesWithBilling := mode == "stripe-reconcile" || (mode == "appstore-reconcile" && enabled)
			wantAuth0 := mode == "dormant-cleanup" || mode == "subscription-sweep" || reconcilesWithBilling
			wantHooks := mode == "subscription-sweep" || reconcilesWithBilling

			ec := envContext{env: "prod", subscriptionWebhooks: &hooks, stripe: testStripeSettings(enabled)}
			got := envByName(addGoWorkerEnv(nil, ec, mode))
			for _, name := range []string{"AUTH0_DOMAIN", "AUTH0_M2M_CLIENT_ID", "AUTH0_M2M_CLIENT_SECRET"} {
				if _, ok := got[name]; ok != wantAuth0 {
					t.Errorf("enabled=%v %s has %s = %v, want %v", enabled, mode, name, ok, wantAuth0)
				}
			}
			if _, ok := got["SUBSCRIPTION_WEBHOOKS"]; ok != wantHooks {
				t.Errorf("enabled=%v %s has SUBSCRIPTION_WEBHOOKS = %v, want %v", enabled, mode, ok, wantHooks)
			}
		}
	}
}

func TestWorkerSecretsCoverEverySecretRef(t *testing.T) {
	t.Parallel()
	hooks := pulumi.String("[]").ToStringOutput()

	contexts := map[string]envContext{
		"nothing set": {env: "prod"},
		"billing off": {env: "prod", subscriptionWebhooks: &hooks, stripe: testStripeSettings(false)},
		"billing on":  {env: "prod", subscriptionWebhooks: &hooks, stripe: testStripeSettings(true)},
	}
	for label, ec := range contexts {
		for _, mode := range allWorkerModes {
			declared := secretNames(workerSecrets(ec, mode))
			used := map[string]bool{}
			for name, v := range envByName(addGoWorkerEnv(nil, ec, mode)) {
				if v.SecretRef == nil {
					continue
				}
				ref := string(v.SecretRef.(pulumi.String))
				used[ref] = true
				if !declared[ref] {
					t.Errorf("%s %s: %s refers to undeclared secret %q", label, mode, name, ref)
				}
			}
			for _, name := range []string{"stripe-secret-key", "stripe-webhook-secret", "subscription-webhooks", "auth0-m2m-client-secret"} {
				if declared[name] && !used[name] {
					t.Errorf("%s %s: secret %q is declared but unused", label, mode, name)
				}
			}
		}
	}
}

func TestAPIContainerAppGetsStripeConfig(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("environment.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`secrets = append\(secrets, stripe\.secrets\(\)\.\.\.\)`,
		`apiEnvVars = append\(apiEnvVars, stripe\.envVars\(\)\.\.\.\)`,
	} {
		if !regexp.MustCompile(want).Match(src) {
			t.Errorf("environment.go does not match %s", want)
		}
	}
}

func TestStackFilesSetStripeEnabled(t *testing.T) {
	t.Parallel()
	for file, enabled := range map[string]string{"Pulumi.dev.yaml": "true", "Pulumi.prod.yaml": "false"} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !regexp.MustCompile(`(?m)^\s*town-crier:stripeEnabled: "` + enabled + `"$`).Match(src) {
			t.Errorf("%s must set town-crier:stripeEnabled: %q", file, enabled)
		}
	}
}

func TestStackFilesWithStripeOnSetEveryPrice(t *testing.T) {
	t.Parallel()
	for _, file := range []string{"Pulumi.dev.yaml", "Pulumi.prod.yaml"} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !regexp.MustCompile(`(?m)^\s*town-crier:stripeEnabled: "?true"?`).Match(src) {
			continue
		}
		seen := map[string]string{}
		for _, key := range stripeConfigKeys {
			if !strings.HasPrefix(key, "stripePrice") {
				continue
			}
			m := regexp.MustCompile(`(?m)^\s*town-crier:` + key + `: "?(price_[A-Za-z0-9]+)"?$`).FindSubmatch(src)
			if m == nil {
				t.Errorf("%s must set town-crier:%s to a Stripe price id", file, key)
				continue
			}
			id := string(m[1])
			if other, dup := seen[id]; dup {
				t.Errorf("%s uses %s for both %s and %s", file, id, other, key)
			}
			seen[id] = key
		}
	}
}

func TestProdStripeOnRequiresReconcileHeartbeat(t *testing.T) {
	t.Parallel()
	stack, err := os.ReadFile("Pulumi.prod.yaml")
	if err != nil {
		t.Fatal(err)
	}
	shared, err := os.ReadFile("shared.go")
	if err != nil {
		t.Fatal(err)
	}
	query := regexp.MustCompile("const jobAbsenceDailyQuery = `[^\n]*").Find(shared)
	if query == nil {
		t.Fatal("jobAbsenceDailyQuery not found in shared.go")
	}
	on := regexp.MustCompile(`(?m)^\s*town-crier:stripeEnabled: "?true"?`).Match(stack)
	if on && !strings.Contains(string(query), `"Stripe Reconcile Cycle"`) {
		t.Error(`Stripe is on in prod: add "Stripe Reconcile Cycle" to jobAbsenceDailyQuery in shared.go`)
	}
}
