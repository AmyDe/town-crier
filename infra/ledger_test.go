package main

import (
	"os"
	"regexp"
	"testing"

	"github.com/pulumi/pulumi-azure-native-sdk/app/v3"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

func TestAddGoWorkerEnv_OnlyLedgerWritersGetLedgerMode(t *testing.T) {
	t.Parallel()
	writers := map[string]bool{"subscription-sweep": true, "appstore-reconcile": true, "stripe-reconcile": true, "play-reconcile": true}
	for _, mode := range allWorkerModes {
		var got []string
		for _, in := range addGoWorkerEnv(nil, envContext{env: "prod", subscriptionLedgerMode: "shadow"}, mode) {
			if v, ok := in.(app.EnvironmentVarArgs); ok && v.Name == pulumi.String("SUBSCRIPTION_LEDGER_MODE") {
				got = append(got, string(v.Value.(pulumi.String)))
			}
		}
		switch {
		case !writers[mode] && len(got) != 0:
			t.Errorf("%s has SUBSCRIPTION_LEDGER_MODE %v, want none", mode, got)
		case writers[mode] && (len(got) != 1 || got[0] != "shadow"):
			t.Errorf("%s SUBSCRIPTION_LEDGER_MODE = %v, want [shadow]", mode, got)
		}
	}
}

func TestAPIContainerAppGetsLedgerModeFromConfig(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("environment.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)

	if !regexp.MustCompile(`subscriptionLedgerMode := conf\.Require\("subscriptionLedgerMode"\)`).MatchString(text) {
		t.Error("subscriptionLedgerMode must be a required config key")
	}
	if !regexp.MustCompile(`"SUBSCRIPTION_LEDGER_MODE"\), Value: pulumi\.String\(subscriptionLedgerMode\)`).MatchString(text) {
		t.Error("API container app must set SUBSCRIPTION_LEDGER_MODE from config")
	}
}

func TestStackFilesSetSubscriptionLedgerMode(t *testing.T) {
	t.Parallel()
	for file, mode := range map[string]string{"Pulumi.dev.yaml": "primary", "Pulumi.prod.yaml": "primary"} {
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		line := regexp.MustCompile(`(?m)^\s*town-crier:subscriptionLedgerMode: "` + mode + `"$`)
		if !line.Match(src) {
			t.Errorf("%s must set town-crier:subscriptionLedgerMode: %q", file, mode)
		}
	}
}
