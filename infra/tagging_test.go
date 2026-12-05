package main

import (
	"strings"
	"testing"

	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

const (
	testDataPrincipal = "data-principal"
	testEvalPrincipal = "eval-principal"
)

func runTagging(t *testing.T, env string) *recordingMocks {
	t.Helper()
	return runTaggingWithNano(t, env, true)
}

func runTaggingWithNano(t *testing.T, env string, nano bool) *recordingMocks {
	t.Helper()
	return runWithMocks(t, func(ctx *pulumi.Context) error {
		return createTagging(ctx, env, pulumi.String("rg").ToStringOutput(),
			pulumi.String(testDataPrincipal).ToStringOutput(), testEvalPrincipal, nano, pulumi.StringMap{})
	})
}

func deploymentNames(t *testing.T, mocks *recordingMocks) []string {
	t.Helper()
	var names []string
	for _, d := range mocks.byType("azure-native:cognitiveservices:Deployment") {
		names = append(names, prop(t, d.inputs, "deploymentName").StringValue())
	}
	return names
}

func TestCreateTagging_DevAccountIsKeylessAIServices(t *testing.T) {
	t.Parallel()
	mocks := runTagging(t, "dev")

	accounts := mocks.byType("azure-native:cognitiveservices:Account")
	if len(accounts) != 1 {
		t.Fatalf("got %d accounts, want 1", len(accounts))
	}
	in := accounts[0].inputs
	if got := prop(t, in, "kind").StringValue(); got != "AIServices" {
		t.Errorf("kind = %q", got)
	}
	props := prop(t, in, "properties").ObjectValue()
	if !prop(t, props, "disableLocalAuth").BoolValue() {
		t.Error("disableLocalAuth must be true")
	}
	if got := prop(t, props, "customSubDomainName").StringValue(); got != "oai-town-crier-dev" {
		t.Errorf("customSubDomainName = %q", got)
	}
}

func TestCreateTagging_DevDeploymentsAreGlobalStandard(t *testing.T) {
	t.Parallel()
	mocks := runTagging(t, "dev")

	deployments := mocks.byType("azure-native:cognitiveservices:Deployment")
	if len(deployments) != 3 {
		t.Fatalf("got %d deployments, want 3", len(deployments))
	}
	for _, d := range deployments {
		sku := prop(t, d.inputs, "sku").ObjectValue()
		if got := prop(t, sku, "name").StringValue(); got != "GlobalStandard" {
			t.Errorf("%s sku = %q", d.name, got)
		}
	}
}

func TestCreateTagging_NanoGateOffDeploysOnlyGptOss(t *testing.T) {
	t.Parallel()
	mocks := runTaggingWithNano(t, "dev", false)

	names := deploymentNames(t, mocks)
	if len(names) != 1 || names[0] != "gpt-oss-120b" {
		t.Errorf("deployments = %v, want [gpt-oss-120b]", names)
	}
}

func TestCreateTagging_NanoGateOnDeploysAllThree(t *testing.T) {
	t.Parallel()
	mocks := runTaggingWithNano(t, "dev", true)

	got := strings.Join(deploymentNames(t, mocks), ",")
	if got != "gpt-oss-120b,gpt-5-nano,gpt-4.1-nano" {
		t.Errorf("deployments = %s", got)
	}
}

func TestCreateTagging_ProdCreatesNothing(t *testing.T) {
	t.Parallel()
	mocks := runTagging(t, "prod")

	for _, r := range mocks.resources {
		if strings.HasPrefix(r.typ, "azure-native:cognitiveservices:") || strings.HasPrefix(r.typ, "azure-native:authorization:") {
			t.Errorf("prod registered %s", r.typ)
		}
	}
}

func TestCreateTagging_DevGrantsCognitiveServicesUser(t *testing.T) {
	t.Parallel()
	mocks := runTagging(t, "dev")

	want := map[string]string{testDataPrincipal: "ServicePrincipal", testEvalPrincipal: "User"}
	for _, ra := range mocks.byType("azure-native:authorization:RoleAssignment") {
		role := prop(t, ra.inputs, "roleDefinitionId").StringValue()
		if !strings.HasSuffix(role, "/"+cognitiveServicesUserRoleID) {
			continue
		}
		if scope := prop(t, ra.inputs, "scope").StringValue(); !strings.Contains(scope, "/accounts/oai-town-crier-dev") {
			t.Errorf("scope = %q", scope)
		}
		principal := prop(t, ra.inputs, "principalId").StringValue()
		wantType, ok := want[principal]
		if !ok {
			t.Errorf("unexpected principal %q", principal)
			continue
		}
		if got := prop(t, ra.inputs, "principalType").StringValue(); got != wantType {
			t.Errorf("%s principalType = %q, want %q", principal, got, wantType)
		}
		delete(want, principal)
	}
	for p := range want {
		t.Errorf("no Cognitive Services User assignment for %s", p)
	}
}
