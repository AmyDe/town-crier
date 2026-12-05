package main

import (
	"fmt"

	"github.com/pulumi/pulumi-azure-native-sdk/authorization/v3"
	"github.com/pulumi/pulumi-azure-native-sdk/cognitiveservices/v3"
	"github.com/pulumi/pulumi-azure-native-sdk/consumption/v3"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
)

const (
	cognitiveServicesUserRoleID = "a97b65f3-24c7-4388-baec-2e87135dc908"
	taggingDeploymentName       = "gpt-oss-120b"
	taggingDeploymentCapacity   = 50
	taggingBudgetAmount         = 5
	taggingBudgetStart          = "2026-12-01T00:00:00Z"
)

func taggingAccountName(env string) string { return "oai-town-crier-" + env }

func taggingEndpoint(env string) string {
	return fmt.Sprintf("https://%s.openai.azure.com/openai/v1/", taggingAccountName(env))
}

// createTagging provisions the per-environment Azure OpenAI account, the gpt-oss-120b deployment
// and a monthly budget on the account. Local auth is disabled, so callers authenticate with Entra
// ID via the Cognitive Services User role granted to the data identity and, when evalPrincipalID
// is set (dev only), to the eval principal.
func createTagging(ctx *pulumi.Context, env string, resourceGroupName pulumi.StringOutput,
	dataIdentityPrincipalID pulumi.StringOutput, evalPrincipalID string, alertEmail pulumi.StringOutput,
	tags pulumi.StringMap) error {
	accountName := taggingAccountName(env)

	// AIServices rather than OpenAI so the OpenAI-OSS model format is deployable.
	account, err := cognitiveservices.NewAccount(ctx, accountName, &cognitiveservices.AccountArgs{
		AccountName:       pulumi.String(accountName),
		ResourceGroupName: resourceGroupName,
		Location:          pulumi.String("uksouth"),
		Kind:              pulumi.String("AIServices"),
		Sku:               &cognitiveservices.SkuArgs{Name: pulumi.String("S0")},
		Properties: &cognitiveservices.AccountPropertiesArgs{
			CustomSubDomainName: pulumi.String(accountName),
			DisableLocalAuth:    pulumi.Bool(true),
			PublicNetworkAccess: pulumi.String("Enabled"),
		},
		Tags: tags,
	})
	if err != nil {
		return err
	}

	_, err = cognitiveservices.NewDeployment(ctx, fmt.Sprintf("%s-%s", accountName, taggingDeploymentName), &cognitiveservices.DeploymentArgs{
		AccountName:       account.Name,
		ResourceGroupName: resourceGroupName,
		DeploymentName:    pulumi.String(taggingDeploymentName),
		Sku: &cognitiveservices.SkuArgs{
			Name:     pulumi.String("GlobalStandard"),
			Capacity: pulumi.Int(taggingDeploymentCapacity),
		},
		Properties: &cognitiveservices.DeploymentPropertiesArgs{
			Model: &cognitiveservices.DeploymentModelArgs{
				Format:  pulumi.String("OpenAI-OSS"),
				Name:    pulumi.String(taggingDeploymentName),
				Version: pulumi.String("4"),
			},
		},
	})
	if err != nil {
		return err
	}

	roleDefinitionID := pulumi.Sprintf("/subscriptions/%s/providers/Microsoft.Authorization/roleDefinitions/%s",
		subscriptionFromID(account.ID()), cognitiveServicesUserRoleID)
	grants := []struct {
		name          string
		principalID   pulumi.StringInput
		principalType authorization.PrincipalType
	}{
		{"tagging-data-identity-cognitive-services-user", dataIdentityPrincipalID, authorization.PrincipalTypeServicePrincipal},
	}
	if evalPrincipalID != "" {
		grants = append(grants, struct {
			name          string
			principalID   pulumi.StringInput
			principalType authorization.PrincipalType
		}{"tagging-eval-user-cognitive-services-user", pulumi.String(evalPrincipalID), authorization.PrincipalTypeUser})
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

	if err = createTaggingBudget(ctx, env, account, alertEmail); err != nil {
		return err
	}

	ctx.Export("taggingEndpoint", pulumi.String(taggingEndpoint(env)))
	return nil
}

func createTaggingBudget(ctx *pulumi.Context, env string, account *cognitiveservices.Account, alertEmail pulumi.StringOutput) error {
	name := "budget-oai-" + env
	contacts := pulumi.StringArray{alertEmail}
	notification := func(thresholdType string, threshold float64) *consumption.NotificationArgs {
		return &consumption.NotificationArgs{
			Enabled:       pulumi.Bool(true),
			Operator:      consumption.OperatorTypeGreaterThan,
			Threshold:     pulumi.Float64(threshold),
			ThresholdType: pulumi.String(thresholdType),
			ContactEmails: contacts,
			Locale:        consumption.CultureCode_En_Gb,
		}
	}
	_, err := consumption.NewBudget(ctx, name, &consumption.BudgetArgs{
		BudgetName: pulumi.String(name),
		Scope:      pulumi.Sprintf("/subscriptions/%s", subscriptionFromID(account.ID())),
		Amount:     pulumi.Float64(taggingBudgetAmount),
		Category:   consumption.CategoryTypeCost,
		TimeGrain:  consumption.TimeGrainTypeMonthly,
		TimePeriod: &consumption.BudgetTimePeriodArgs{StartDate: pulumi.String(taggingBudgetStart)},
		Filter: &consumption.BudgetFilterArgs{
			Dimensions: &consumption.BudgetComparisonExpressionArgs{
				Name:     pulumi.String("ResourceId"),
				Operator: pulumi.String(string(consumption.BudgetOperatorTypeIn)),
				Values:   pulumi.StringArray{account.ID().ToStringOutput()},
			},
		},
		Notifications: consumption.NotificationMap{
			"actual_GreaterThan_50_Percent":      notification(string(consumption.ThresholdTypeActual), 50),
			"actual_GreaterThan_100_Percent":     notification(string(consumption.ThresholdTypeActual), 100),
			"forecasted_GreaterThan_100_Percent": notification("Forecasted", 100),
		},
	})
	return err
}
