package main

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/pulumi/pulumi-azure-native-sdk/app/v3"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

func TestAPIContainerAppDeclaresIngressTrafficInsteadOfIgnoringIt(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("environment.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)

	if strings.Contains(text, `"configuration.ingress.traffic"`) {
		t.Error("ignoreChanges on configuration.ingress.traffic fails when the program omits the array; declare Traffic instead")
	}
	if !regexp.MustCompile(`Traffic:\s+apiIngressTraffic\(\)`).MatchString(text) {
		t.Error("API ingress must declare Traffic via apiIngressTraffic()")
	}
}

func TestAPIContainerAppDeclaresIdentitySettingsAndTargetLabel(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("environment.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)

	if !regexp.MustCompile(`IdentitySettings:\s+app\.IdentitySettingsArray\{\}`).MatchString(text) {
		t.Error("API configuration must declare an empty IdentitySettings to match what ACA returns")
	}
	if !regexp.MustCompile(`TargetLabel:\s+pulumi\.String\(""\)`).MatchString(text) {
		t.Error("API configuration must declare an empty TargetLabel to match what ACA returns")
	}
}

func TestACRRegistryCredentials_DeclaresEmptyFieldsAzureReturns(t *testing.T) {
	t.Parallel()
	credentials := acrRegistryCredentials(pulumi.String("registry.example"), pulumi.String("identity-id"))

	if len(credentials) != 1 {
		t.Fatalf("got %d registries, want 1", len(credentials))
	}
	got, ok := credentials[0].(*app.RegistryCredentialsArgs)
	if !ok {
		t.Fatalf("got %T, want *app.RegistryCredentialsArgs", credentials[0])
	}
	want := app.RegistryCredentialsArgs{
		Server:            pulumi.String("registry.example"),
		Identity:          pulumi.String("identity-id"),
		Username:          pulumi.String(""),
		PasswordSecretRef: pulumi.String(""),
	}
	if *got != want {
		t.Errorf("got %+v, want %+v", *got, want)
	}
}

func TestContainerRegistriesUseSharedCredentialsHelper(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("environment.go")
	if err != nil {
		t.Fatal(err)
	}

	for _, value := range regexp.MustCompile(`Registries:\s+(.*)`).FindAllStringSubmatch(string(src), -1) {
		if !strings.HasPrefix(value[1], "acrRegistryCredentials(") {
			t.Errorf("Registries must use acrRegistryCredentials to avoid permanent drift, got %q", value[1])
		}
	}
}
