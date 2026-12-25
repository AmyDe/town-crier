package main

import (
	"strings"
	"testing"

	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi/config"
)

func TestMonitorTableCondition_AllowlistsOnlyPersonalDataFreeTables(t *testing.T) {
	t.Parallel()
	for _, table := range []string{"AppRequests", "AppDependencies", "AppExceptions", "AppAvailabilityResults", "ContainerAppSystemLogs"} {
		if !strings.Contains(monitorTableCondition, "'"+table+"'") {
			t.Errorf("%s missing from the monitor allowlist", table)
		}
	}
	for _, table := range []string{"ContainerAppHTTPLogs", "AppTraces", "ContainerAppConsoleLogs", "ACSEmailStatusUpdateOperational"} {
		if strings.Contains(monitorTableCondition, "'"+table+"'") {
			t.Errorf("%s holds personal data and must not be allowlisted", table)
		}
	}
}

func TestSharedStackLogAlerts_DoNotReadResultCodeAsHTTPStatus(t *testing.T) {
	t.Setenv("ARM_SUBSCRIPTION_ID", "sub-1")

	stackConfig := func(info *pulumi.RunInfo) {
		info.Config = map[string]string{
			"town-crier:ciServicePrincipalId":          "ci-sp",
			"town-crier:monitorServicePrincipalId":     "monitor-sp",
			"town-crier:postgresAadAdminObjectId":      "admin-id",
			"town-crier:postgresAadAdminPrincipalName": "admin-name",
			"town-crier:alertEmail":                    "alerts@example.com",
		}
	}
	mocks := runWithMocks(t, func(ctx *pulumi.Context) error {
		return runSharedStack(ctx, config.New(ctx, "town-crier"), pulumi.StringMap{})
	}, stackConfig)

	queries := map[string]string{}
	for _, rule := range mocks.byType("azure-native:monitor:ScheduledQueryRule") {
		criteria := prop(t, rule.inputs, "criteria").ObjectValue()
		for _, condition := range prop(t, criteria, "allOf").ArrayValue() {
			queries[rule.name] += prop(t, condition.ObjectValue(), "query").StringValue()
		}
	}

	for _, name := range []string{"alert-api-5xx-prod", "alert-appstore-webhook-failures-prod"} {
		if queries[name] == "" {
			t.Errorf("no query rendered for %s", name)
		}
	}
	for name, query := range queries {
		if strings.Contains(strings.ToLower(query), "resultcode") {
			t.Errorf(`%s reads ResultCode, which holds the OTel span status, not the HTTP status: use Properties["http.response.status_code"]`, name)
		}
	}
}

// TestSharePageAnalyticsQueries_RetainInvariants pins the substrings in isLikelyBotQuery and
// sharePageHumanTrafficQuery that the compiler cannot check but a future
// edit could easily break silently: the prod-only filter (dev and prod share one App Insights
// component), both share-page route prefixes, and the robots.txt AI-crawler allowlist tokens
// that IsLikelyBot must still treat as bots for volume-counting purposes.
func TestSharePageAnalyticsQueries_RetainInvariants(t *testing.T) {
	t.Parallel()

	t.Run("sharePageHumanTrafficQuery", func(t *testing.T) {
		t.Parallel()

		wantSubstrings := []string{
			`tostring(Properties["deployment.environment"]) == "prod"`,
			`Path startswith "/a/" or Path startswith "/og/"`,
		}
		for _, want := range wantSubstrings {
			if !strings.Contains(sharePageHumanTrafficQuery, want) {
				t.Errorf("sharePageHumanTrafficQuery missing invariant substring %q", want)
			}
		}
	})

	t.Run("isLikelyBotQuery AI-crawler tokens", func(t *testing.T) {
		t.Parallel()

		// robots.txt (web/public/robots.txt) explicitly welcomes these AI crawlers for
		// SEO/discoverability, but welcomed still means bot traffic for this volume count.
		wantTokens := []string{
			"gptbot", "oai-searchbot", "chatgpt-user", "google-extended",
			"claudebot", "claude-user", "anthropic-ai",
			"perplexitybot", "perplexity-user", "ccbot", "applebot-extended",
		}
		for _, token := range wantTokens {
			if !strings.Contains(isLikelyBotQuery, token) {
				t.Errorf("isLikelyBotQuery missing AI-crawler token %q", token)
			}
		}
	})
}
