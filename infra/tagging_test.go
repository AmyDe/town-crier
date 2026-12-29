package main

import (
	"sort"
	"strings"
	"testing"

	"github.com/pulumi/pulumi-azure-native-sdk/app/v3"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

const (
	testDataPrincipal = "data-principal"
	testEvalPrincipal = "eval-principal"
	testAlertEmail    = "alerts@example.invalid"
)

func runTagging(t *testing.T, env string) *recordingMocks {
	t.Helper()
	eval := ""
	if env == "dev" {
		eval = testEvalPrincipal
	}
	return runWithMocks(t, func(ctx *pulumi.Context) error {
		return createTagging(ctx, env, pulumi.String("rg").ToStringOutput(),
			pulumi.String(testDataPrincipal).ToStringOutput(), eval,
			pulumi.String(testAlertEmail).ToStringOutput(), pulumi.StringMap{})
	})
}

func taggingEnvVars(ec envContext, mode string) map[string]string {
	out := map[string]string{}
	for _, in := range addGoWorkerEnv(nil, ec, mode) {
		v, ok := in.(app.EnvironmentVarArgs)
		if !ok {
			continue
		}
		name := string(v.Name.(pulumi.String))
		if strings.HasPrefix(name, "TAGGING_") {
			out[name] = string(v.Value.(pulumi.String))
		}
	}
	return out
}

func TestCreateTagging_AccountIsKeylessAIServices(t *testing.T) {
	t.Parallel()
	for _, env := range []string{"dev", "prod"} {
		mocks := runTagging(t, env)

		accounts := mocks.byType("azure-native:cognitiveservices:Account")
		if len(accounts) != 1 {
			t.Fatalf("%s: got %d accounts, want 1", env, len(accounts))
		}
		in := accounts[0].inputs
		if got := prop(t, in, "kind").StringValue(); got != "AIServices" {
			t.Errorf("%s kind = %q", env, got)
		}
		props := prop(t, in, "properties").ObjectValue()
		if !prop(t, props, "disableLocalAuth").BoolValue() {
			t.Errorf("%s disableLocalAuth must be true", env)
		}
		if got := prop(t, props, "customSubDomainName").StringValue(); got != "oai-town-crier-"+env {
			t.Errorf("%s customSubDomainName = %q", env, got)
		}
	}
}

func TestCreateTagging_DevLogicalNamesUnchanged(t *testing.T) {
	t.Parallel()
	mocks := runTagging(t, "dev")

	if got := mocks.byType("azure-native:cognitiveservices:Account")[0].name; got != "oai-town-crier-dev" {
		t.Errorf("account logical name = %q", got)
	}
	if got := mocks.byType("azure-native:cognitiveservices:Deployment")[0].name; got != "oai-town-crier-dev-gpt-oss-120b" {
		t.Errorf("deployment logical name = %q", got)
	}
	var names []string
	for _, ra := range mocks.byType("azure-native:authorization:RoleAssignment") {
		names = append(names, ra.name)
	}
	sort.Strings(names)
	want := "tagging-data-identity-cognitive-services-user,tagging-eval-user-cognitive-services-user"
	if got := strings.Join(names, ","); got != want {
		t.Errorf("role assignment names = %s, want %s", got, want)
	}
}

func TestCreateTagging_EachEnvHasOneGlobalStandardGptOssDeployment(t *testing.T) {
	t.Parallel()
	for _, env := range []string{"dev", "prod"} {
		mocks := runTagging(t, env)

		deployments := mocks.byType("azure-native:cognitiveservices:Deployment")
		if len(deployments) != 1 {
			t.Fatalf("%s: got %d deployments, want 1", env, len(deployments))
		}
		d := deployments[0]
		if got := prop(t, d.inputs, "deploymentName").StringValue(); got != "gpt-oss-120b" {
			t.Errorf("%s deployment = %q", env, got)
		}
		sku := prop(t, d.inputs, "sku").ObjectValue()
		if got := prop(t, sku, "name").StringValue(); got != "GlobalStandard" {
			t.Errorf("%s sku = %q", env, got)
		}
	}
}

func TestCreateTagging_GrantsCognitiveServicesUser(t *testing.T) {
	t.Parallel()
	cases := map[string]map[string]string{
		"dev":  {testDataPrincipal: "ServicePrincipal", testEvalPrincipal: "User"},
		"prod": {testDataPrincipal: "ServicePrincipal"},
	}
	for env, want := range cases {
		mocks := runTagging(t, env)

		assignments := mocks.byType("azure-native:authorization:RoleAssignment")
		if len(assignments) != len(want) {
			t.Errorf("%s: got %d role assignments, want %d", env, len(assignments), len(want))
		}
		for _, ra := range assignments {
			role := prop(t, ra.inputs, "roleDefinitionId").StringValue()
			if !strings.HasSuffix(role, "/"+cognitiveServicesUserRoleID) {
				t.Errorf("%s unexpected role %q", env, role)
			}
			if scope := prop(t, ra.inputs, "scope").StringValue(); !strings.Contains(scope, "/accounts/oai-town-crier-"+env) {
				t.Errorf("%s scope = %q", env, scope)
			}
			principal := prop(t, ra.inputs, "principalId").StringValue()
			wantType, ok := want[principal]
			if !ok {
				t.Errorf("%s unexpected principal %q", env, principal)
				continue
			}
			if got := prop(t, ra.inputs, "principalType").StringValue(); got != wantType {
				t.Errorf("%s %s principalType = %q, want %q", env, principal, got, wantType)
			}
			delete(want, principal)
		}
		for p := range want {
			t.Errorf("%s: no Cognitive Services User assignment for %s", env, p)
		}
	}
}

func TestCreateTagging_BudgetFiltersOnAccount(t *testing.T) {
	t.Parallel()
	for _, env := range []string{"dev", "prod"} {
		mocks := runTagging(t, env)

		budgets := mocks.byType("azure-native:consumption:Budget")
		if len(budgets) != 1 {
			t.Fatalf("%s: got %d budgets, want 1", env, len(budgets))
		}
		in := budgets[0].inputs
		if got := prop(t, in, "budgetName").StringValue(); got != "budget-oai-"+env {
			t.Errorf("%s budgetName = %q", env, got)
		}
		if got := prop(t, in, "amount").NumberValue(); got != 5 {
			t.Errorf("%s amount = %v", env, got)
		}
		if got := prop(t, in, "timeGrain").StringValue(); got != "Monthly" {
			t.Errorf("%s timeGrain = %q", env, got)
		}
		dim := prop(t, prop(t, in, "filter").ObjectValue(), "dimensions").ObjectValue()
		if got := prop(t, dim, "name").StringValue(); got != "ResourceId" {
			t.Errorf("%s filter name = %q", env, got)
		}
		if got := prop(t, dim, "operator").StringValue(); got != "In" {
			t.Errorf("%s filter operator = %q", env, got)
		}
		values := prop(t, dim, "values").ArrayValue()
		if len(values) != 1 || !strings.Contains(values[0].StringValue(), "/accounts/oai-town-crier-"+env) {
			t.Errorf("%s filter values = %v", env, values)
		}
		if got := len(prop(t, in, "notifications").ObjectValue()); got != 3 {
			t.Errorf("%s notifications = %d, want 3", env, got)
		}
	}
}

func TestAddGoWorkerEnv_OnlyPollGetsTaggingEnv(t *testing.T) {
	t.Parallel()
	modes := []string{"poll", "digest", "hourly-digest", "pg-purge", "dormant-cleanup", "subscription-sweep", "appstore-reconcile", "subscription-ledger-backfill", "play-reconcile"}
	for _, mode := range modes {
		got := taggingEnvVars(envContext{env: "prod"}, mode)
		if mode != "poll" {
			if len(got) != 0 {
				t.Errorf("%s has tagging env %v", mode, got)
			}
			continue
		}
		want := map[string]string{
			"TAGGING_ENABLED":          "false",
			"TAGGING_ENDPOINT":         "https://oai-town-crier-prod.openai.azure.com/openai/v1/",
			"TAGGING_DEPLOYMENT":       "gpt-oss-120b",
			"TAGGING_REASONING_EFFORT": "low",
		}
		if len(got) != len(want) {
			t.Errorf("poll tagging env = %v, want %v", got, want)
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("poll %s = %q, want %q", k, got[k], v)
			}
		}
	}
}

func TestAddGoWorkerEnv_TaggingEnabledFollowsConfig(t *testing.T) {
	t.Parallel()
	got := taggingEnvVars(envContext{env: "dev", taggingEnabled: true}, "poll")
	if got["TAGGING_ENABLED"] != "true" {
		t.Errorf("TAGGING_ENABLED = %q, want true", got["TAGGING_ENABLED"])
	}
	if got["TAGGING_ENDPOINT"] != "https://oai-town-crier-dev.openai.azure.com/openai/v1/" {
		t.Errorf("TAGGING_ENDPOINT = %q", got["TAGGING_ENDPOINT"])
	}
}
