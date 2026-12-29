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
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi/config"
)

var playRequiredKeys = []string{
	"playPackageName",
	"playServiceAccountJson",
	"playRtdnAudience",
	"playRtdnServiceAccount",
}

var fullPlayEnv = []string{
	"PLAY_ALLOW_TEST_PURCHASES",
	"PLAY_BILLING_ENABLED",
	"PLAY_PACKAGE_NAME",
	"PLAY_RTDN_AUDIENCE",
	"PLAY_RTDN_SERVICE_ACCOUNT",
	"PLAY_SERVICE_ACCOUNT_JSON",
}

func testPlaySettings(enabled bool) playSettings {
	account := pulumi.String("{}").ToStringOutput()
	return playSettings{
		enabled:            enabled,
		packageName:        "uk.example.app",
		serviceAccountJSON: &account,
		rtdnAudience:       "https://example.test/v1/webhooks/googleplay",
		rtdnServiceAccount: "push@example.test",
		allowTestPurchases: true,
	}
}

func playEnvNames(vars app.EnvironmentVarArray) []string {
	var names []string
	for name := range envByName(vars) {
		if strings.HasPrefix(name, "PLAY_") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

func TestCheckPlayConfig(t *testing.T) {
	t.Parallel()

	get := func(values map[string]string) func(string) string {
		return func(k string) string { return values[k] }
	}
	all := map[string]string{}
	for _, k := range playRequiredKeys {
		all[k] = "set"
	}

	t.Run("disabled needs nothing", func(t *testing.T) {
		t.Parallel()
		if err := checkPlayConfig("prod", false, get(nil)); err != nil {
			t.Errorf("err = %v, want nil", err)
		}
	})
	t.Run("enabled and complete", func(t *testing.T) {
		t.Parallel()
		if err := checkPlayConfig("prod", true, get(all)); err != nil {
			t.Errorf("err = %v, want nil", err)
		}
	})
	t.Run("enabled names every missing key", func(t *testing.T) {
		t.Parallel()
		err := checkPlayConfig("dev", true, get(nil))
		if err == nil {
			t.Fatal("err = nil, want missing keys")
		}
		for _, k := range playRequiredKeys {
			if !strings.Contains(err.Error(), "town-crier:"+k) {
				t.Errorf("error %q does not name %s", err, k)
			}
		}
	})
	for _, enabled := range []bool{false, true} {
		values := map[string]string{"playAllowTestPurchases": "true"}
		for k, v := range all {
			values[k] = v
		}
		if err := checkPlayConfig("prod", enabled, get(values)); err == nil || !strings.Contains(err.Error(), "playAllowTestPurchases") {
			t.Errorf("prod enabled=%v err = %v, want test purchases refused", enabled, err)
		}
		if err := checkPlayConfig("dev", enabled, get(values)); err != nil {
			t.Errorf("dev enabled=%v err = %v, want nil", enabled, err)
		}
	}
}

func TestLoadPlaySettings_RunsTheConfigCheck(t *testing.T) {
	t.Setenv("ARM_SUBSCRIPTION_ID", "sub-1")
	err := pulumi.RunErr(func(ctx *pulumi.Context) error {
		_, err := loadPlaySettings(config.New(ctx, "town-crier"), "prod")
		return err
	}, pulumi.WithMocks("town-crier", "prod", &recordingMocks{}), func(info *pulumi.RunInfo) {
		info.Config = map[string]string{"town-crier:playBillingEnabled": "true"}
	})
	if err == nil || !strings.Contains(err.Error(), "town-crier:playPackageName") {
		t.Errorf("err = %v, want it to name the missing keys", err)
	}
}

func TestPlaySettings_UnsetEmitsNothing(t *testing.T) {
	t.Parallel()
	var p playSettings
	if got := p.envVars(); len(got) != 0 {
		t.Errorf("env = %v, want none", got)
	}
	if got := p.erasureEnv(); len(got) != 0 {
		t.Errorf("erasure env = %v, want none", got)
	}
	if got := p.secrets(); len(got) != 0 {
		t.Errorf("secrets = %v, want none", got)
	}
}

func TestAddGoWorkerEnv_PlaySpread(t *testing.T) {
	t.Parallel()
	hooks := pulumi.String("[]").ToStringOutput()

	for _, playOn := range []bool{false, true} {
		for _, stripeOn := range []bool{false, true} {
			for _, mode := range allWorkerModes {
				ec := envContext{
					env:                    "dev",
					subscriptionWebhooks:   &hooks,
					subscriptionLedgerMode: "primary",
					stripe:                 testStripeSettings(stripeOn),
					play:                   testPlaySettings(playOn),
				}
				vars := addGoWorkerEnv(nil, ec, mode)
				got := envByName(vars)

				var wantPlay []string
				switch mode {
				case "play-reconcile":
					wantPlay = fullPlayEnv
					if !playOn {
						wantPlay = slices.DeleteFunc(slices.Clone(fullPlayEnv), func(n string) bool { return n == "PLAY_BILLING_ENABLED" })
					}
				case "dormant-cleanup":
					wantPlay = []string{"PLAY_PACKAGE_NAME", "PLAY_SERVICE_ACCOUNT_JSON"}
				}
				if names := playEnvNames(vars); !slices.Equal(names, wantPlay) {
					t.Errorf("play=%v stripe=%v %s play env = %v, want %v", playOn, stripeOn, mode, names, wantPlay)
				}

				if mode != "play-reconcile" {
					continue
				}
				if _, ok := got["SUBSCRIPTION_LEDGER_MODE"]; !ok {
					t.Errorf("play=%v stripe=%v: no SUBSCRIPTION_LEDGER_MODE", playOn, stripeOn)
				}
				for _, name := range []string{"AUTH0_DOMAIN", "AUTH0_M2M_CLIENT_ID", "AUTH0_M2M_CLIENT_SECRET", "SUBSCRIPTION_WEBHOOKS"} {
					if _, ok := got[name]; ok != playOn {
						t.Errorf("play=%v stripe=%v has %s = %v, want %v", playOn, stripeOn, name, ok, playOn)
					}
				}
				var wantStripe []string
				if playOn && stripeOn {
					wantStripe = fullStripeEnv
				}
				if names := billingEnvNames(vars); !slices.Equal(names, wantStripe) {
					t.Errorf("play=%v stripe=%v billing env = %v, want %v", playOn, stripeOn, names, wantStripe)
				}
			}
		}
	}
}

func TestWorkerSecretsCoverEveryPlaySecretRef(t *testing.T) {
	t.Parallel()
	hooks := pulumi.String("[]").ToStringOutput()

	for _, play := range []playSettings{{}, testPlaySettings(false), testPlaySettings(true)} {
		for _, stripeOn := range []bool{false, true} {
			ec := envContext{env: "prod", subscriptionWebhooks: &hooks, stripe: testStripeSettings(stripeOn), play: play}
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
						t.Errorf("play=%v stripe=%v %s: %s refers to undeclared secret %q", play.enabled, stripeOn, mode, name, ref)
					}
				}
				for _, name := range []string{"play-service-account", "stripe-secret-key", "stripe-webhook-secret", "subscription-webhooks", "auth0-m2m-client-secret"} {
					if declared[name] && !used[name] {
						t.Errorf("play=%v stripe=%v %s: secret %q is declared but unused", play.enabled, stripeOn, mode, name)
					}
				}
			}
		}
	}
}

func TestAPIContainerAppGetsPlayConfig(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("environment.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`play, err := loadPlaySettings\(conf, env\)`,
		`secrets = append\(secrets, play\.secrets\(\)\.\.\.\)`,
		`apiEnvVars = append\(apiEnvVars, play\.envVars\(\)\.\.\.\)`,
	} {
		if !regexp.MustCompile(want).Match(src) {
			t.Errorf("environment.go does not match %s", want)
		}
	}
}

func TestStackFilesKeepPlayOff(t *testing.T) {
	t.Parallel()
	for _, file := range []string{"Pulumi.dev.yaml", "Pulumi.prod.yaml"} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !regexp.MustCompile(`(?m)^\s*town-crier:playBillingEnabled: "false"$`).Match(src) {
			t.Errorf(`%s must set town-crier:playBillingEnabled: "false"`, file)
		}
	}
}

func TestProdPlayOnRequiresReconcileHeartbeat(t *testing.T) {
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
	on := regexp.MustCompile(`(?m)^\s*town-crier:playBillingEnabled: "?true"?`).Match(stack)
	if on && !strings.Contains(string(query), `"Play Reconcile Cycle"`) {
		t.Error(`Play is on in prod: add "Play Reconcile Cycle" to jobAbsenceDailyQuery in shared.go`)
	}
}

func TestStoreWebhookAlertCoversBothStoresWithoutANewRule(t *testing.T) {
	t.Setenv("ARM_SUBSCRIPTION_ID", "sub-1")

	mocks := runWithMocks(t, func(ctx *pulumi.Context) error {
		return runSharedStack(ctx, config.New(ctx, "town-crier"), pulumi.StringMap{})
	}, func(info *pulumi.RunInfo) {
		info.Config = map[string]string{
			"town-crier:ciServicePrincipalId":          "ci-sp",
			"town-crier:monitorServicePrincipalId":     "monitor-sp",
			"town-crier:postgresAadAdminObjectId":      "admin-id",
			"town-crier:postgresAadAdminPrincipalName": "admin-name",
			"town-crier:alertEmail":                    "alerts@example.com",
		}
	})

	rules := mocks.byType("azure-native:monitor:ScheduledQueryRule")
	// Log alerts are billed per rule, so a change to this number is a cost decision.
	const wantRules = 10
	if len(rules) != wantRules {
		t.Errorf("log alert rules = %d, want %d", len(rules), wantRules)
	}
	var query string
	for _, rule := range rules {
		if rule.name != "alert-appstore-webhook-failures-prod" {
			continue
		}
		criteria := prop(t, rule.inputs, "criteria").ObjectValue()
		query = prop(t, prop(t, criteria, "allOf").ArrayValue()[0].ObjectValue(), "query").StringValue()
	}
	for _, path := range []string{"POST /v1/webhooks/appstore", "POST /v1/webhooks/googleplay"} {
		if !strings.Contains(query, `"`+path+`"`) {
			t.Errorf("store webhook alert query does not cover %s: %s", path, query)
		}
	}
}
