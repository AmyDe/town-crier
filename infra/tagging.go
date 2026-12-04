package main

import (
	"fmt"

	"github.com/pulumi/pulumi-azure-native-sdk/authorization/v3"
	"github.com/pulumi/pulumi-azure-native-sdk/cognitiveservices/v3"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

const (
	cognitiveServicesUserRoleID = "a97b65f3-24c7-4388-baec-2e87135dc908"
	taggingAccountName          = "oai-town-crier-dev"
	taggingEndpoint             = "https://oai-town-crier-dev.openai.azure.com/openai/v1/"
	taggingDeploymentCapacity   = 50
)

type taggingModel struct {
	format  string
	name    string
	version string
	nano    bool
}

// The subscription has no GlobalStandard quota for the nano models until Microsoft grants it, and
// creating a deployment without quota fails the whole stack update, so they sit behind a flag.
var taggingModels = []taggingModel{
	{"OpenAI-OSS", "gpt-oss-120b", "4", false},
	{"OpenAI", "gpt-5-nano", "2025-08-07", true},
	{"OpenAI", "gpt-4.1-nano", "2025-04-14", true},
}

// createTagging provisions the dev-only Azure OpenAI account and model deployments used by the
// tagging eval. It is a no-op for every environment other than dev. The nano deployments are
// created only when nanoDeployments is true. Local auth is disabled, so callers authenticate with
// Entra ID via the Cognitive Services User role granted to the data identity and the eval principal.
func createTagging(ctx *pulumi.Context, env string, resourceGroupName pulumi.StringOutput,
	dataIdentityPrincipalID pulumi.StringOutput, evalPrincipalID string, nanoDeployments bool,
	tags pulumi.StringMap) error {
	if env != "dev" {
		return nil
	}

	// AIServices rather than OpenAI so the OpenAI-OSS model format is deployable.
	account, err := cognitiveservices.NewAccount(ctx, taggingAccountName, &cognitiveservices.AccountArgs{
		AccountName:       pulumi.String(taggingAccountName),
		ResourceGroupName: resourceGroupName,
		Location:          pulumi.String("uksouth"),
		Kind:              pulumi.String("AIServices"),
		Sku:               &cognitiveservices.SkuArgs{Name: pulumi.String("S0")},
		Properties: &cognitiveservices.AccountPropertiesArgs{
			CustomSubDomainName: pulumi.String(taggingAccountName),
			DisableLocalAuth:    pulumi.Bool(true),
			PublicNetworkAccess: pulumi.String("Enabled"),
		},
		Tags: tags,
	})
	if err != nil {
		return err
	}

	// Azure rejects parallel deployment writes on one account with a 409, so they are chained.
	var previous pulumi.Resource
	for _, m := range taggingModels {
		if m.nano && !nanoDeployments {
			continue
		}
		opts := []pulumi.ResourceOption{}
		if previous != nil {
			opts = append(opts, pulumi.DependsOn([]pulumi.Resource{previous}))
		}
		previous, err = cognitiveservices.NewDeployment(ctx, fmt.Sprintf("%s-%s", taggingAccountName, m.name), &cognitiveservices.DeploymentArgs{
			AccountName:       account.Name,
			ResourceGroupName: resourceGroupName,
			DeploymentName:    pulumi.String(m.name),
			Sku: &cognitiveservices.SkuArgs{
				Name:     pulumi.String("GlobalStandard"),
				Capacity: pulumi.Int(taggingDeploymentCapacity),
			},
			Properties: &cognitiveservices.DeploymentPropertiesArgs{
				Model: &cognitiveservices.DeploymentModelArgs{
					Format:  pulumi.String(m.format),
					Name:    pulumi.String(m.name),
					Version: pulumi.String(m.version),
				},
			},
		}, opts...)
		if err != nil {
			return err
		}
	}

	roleDefinitionID := pulumi.Sprintf("/subscriptions/%s/providers/Microsoft.Authorization/roleDefinitions/%s",
		subscriptionFromID(account.ID()), cognitiveServicesUserRoleID)
	grants := []struct {
		name          string
		principalID   pulumi.StringInput
		principalType authorization.PrincipalType
	}{
		{"tagging-data-identity-cognitive-services-user", dataIdentityPrincipalID, authorization.PrincipalTypeServicePrincipal},
		{"tagging-eval-user-cognitive-services-user", pulumi.String(evalPrincipalID), authorization.PrincipalTypeUser},
	}
	for _, g := range grants {
		_, err = authorization.NewRoleAssignment(ctx, g.name, &authorization.RoleAssignmentArgs{
			Scope:            account.ID(),
			RoleDefinitionId: roleDefinitionID,
			PrincipalId:      g.principalID,
			PrincipalType:    pulumi.String(string(g.principalType)),
		})
		if err != nil {
			return err
		}
	}

	ctx.Export("taggingEndpoint", pulumi.String(taggingEndpoint))
	return nil
}
