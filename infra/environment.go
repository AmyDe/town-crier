package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/pulumi/pulumi-azure-native-sdk/app/v3"
	"github.com/pulumi/pulumi-azure-native-sdk/authorization/v3"
	"github.com/pulumi/pulumi-azure-native-sdk/dbforpostgresql/v3"
	"github.com/pulumi/pulumi-azure-native-sdk/resources/v3"
	"github.com/pulumi/pulumi-azure-native-sdk/storage/v3"
	"github.com/pulumi/pulumi-azure-native-sdk/web/v3"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi"
	"github.com/pulumi/pulumi/sdk/v3/go/pulumi/config"
)

const (
	containerCpu    = 0.25
	containerMemory = "0.5Gi"
	apnsBundleID    = "uk.towncrierapp.mobile"
	// apiContainerPort is shared by the ingress target port and the health probes so the two can't drift.
	apiContainerPort = 8080
	// apiHealthPath is anonymous and makes no dependency calls, so probing it every cycle is free
	// and can't fail from a downstream outage.
	apiHealthPath = "/health"
	// apiOriginCertName is the Cloudflare Origin CA certificate uploaded to the shared
	// Container Apps environment. Both api hosts share it, so it is not per-stack.
	apiOriginCertName = "cert-api-origin-ca"
	// shareOriginCertName is the Cloudflare Origin CA certificate for the share hosts, uploaded
	// to the shared environment out of band like apiOriginCertName.
	shareOriginCertName = "cert-share-origin-ca"
	planItBaseURL       = "https://www.planit.org.uk/"
	// devPollingAreaID is the PlanIt area_id of Kingston upon Thames, the one authority the dev
	// poll job reads. Changing it resets the dev data set.
	devPollingAreaID = "314"
	// 0 forces a full read on every dev poll run; reset to prodPollingFullReadMaxAgeDays when the dev
	// trial ends.
	devPollingFullReadMaxAgeDays  = "0"
	prodPollingFullReadMaxAgeDays = "7"
	// PlanIt is one client across both envs, so the two daily caps must sum to at most 300.
	prodPollingDailyCallCap = "240"
	devPollingDailyCallCap  = "60"
	// PlanIt answered 429 after 18 to 22 calls in one hour in prod (2026-10-05), so both envs
	// stay well below that in any rolling hour.
	pollingHourlyCallCap = "15"
	// The day allowance must stay below the cap, or the night never reads the coverage band.
	prodPollingDayAllowance = "60"
	devPollingDayAllowance  = "15"
)

// cloudflareIPv4Ranges is a snapshot of https://www.cloudflare.com/ips-v4 taken 2026-06-19; refresh it
// when Cloudflare publishes new ranges. IPv4 only on purpose:
// the origin has no AAAA record and ACA ipSecurityRestrictions accepts only IPv4 CIDRs.
var cloudflareIPv4Ranges = []string{
	"173.245.48.0/20",
	"103.21.244.0/22",
	"103.22.200.0/22",
	"103.31.4.0/22",
	"141.101.64.0/18",
	"108.162.192.0/18",
	"190.93.240.0/20",
	"188.114.96.0/20",
	"197.234.240.0/22",
	"198.41.128.0/17",
	"162.158.0.0/15",
	"104.16.0.0/13",
	"104.24.0.0/14",
	"172.64.0.0/13",
	"131.0.72.0/22",
}

// cloudflareIngressIPRestrictions builds the ACA ingress ipSecurityRestrictions:
// one Allow rule per Cloudflare IPv4 range. Once any Allow rule is present, ACA
// denies every other source, so only Cloudflare can reach the origin. The same
// list is applied to both prod and dev (api-dev is also Cloudflare-proxied).
func cloudflareIngressIPRestrictions() app.IpSecurityRestrictionRuleArray {
	rules := make(app.IpSecurityRestrictionRuleArray, 0, len(cloudflareIPv4Ranges))
	for i, cidr := range cloudflareIPv4Ranges {
		rules = append(rules, &app.IpSecurityRestrictionRuleArgs{
			Action:         pulumi.String(string(app.ActionAllow)),
			Name:           pulumi.String(fmt.Sprintf("cloudflare-ipv4-%02d", i+1)),
			IpAddressRange: pulumi.String(cidr),
			Description:    pulumi.String(fmt.Sprintf("Cloudflare published IPv4 range %s", cidr)),
		})
	}
	return rules
}

// apiIngressTraffic declares ACA's default routing (all traffic to the latest revision) because
// Pulumi's ignoreChanges cannot ignore an ingress.traffic array the program omits but Azure returns.
func apiIngressTraffic() app.TrafficWeightArray {
	return app.TrafficWeightArray{
		&app.TrafficWeightArgs{
			LatestRevision: pulumi.Bool(true),
			Weight:         pulumi.Int(100),
		},
	}
}

// acrRegistryCredentials declares the empty username and password reference that Azure returns for
// identity-based pulls; when the program omits them, every refreshed preview proposes to delete them.
func acrRegistryCredentials(server, identity pulumi.StringInput) app.RegistryCredentialsArray {
	return app.RegistryCredentialsArray{
		&app.RegistryCredentialsArgs{
			Server:            server,
			Identity:          identity,
			Username:          pulumi.String(""),
			PasswordSecretRef: pulumi.String(""),
		},
	}
}

// apiHealthProbes leaves timing and threshold fields unset so ACA applies its defaults; the
// endpoint does no work, so there is no latency profile to tune for.
func apiHealthProbes() app.ContainerAppProbeArray {
	httpGet := &app.ContainerAppProbeHttpGetArgs{
		Path: pulumi.String(apiHealthPath),
		Port: pulumi.Int(apiContainerPort),
	}
	return app.ContainerAppProbeArray{
		&app.ContainerAppProbeArgs{
			Type:    pulumi.String(string(app.TypeLiveness)),
			HttpGet: httpGet,
		},
		&app.ContainerAppProbeArgs{
			Type:    pulumi.String(string(app.TypeReadiness)),
			HttpGet: httpGet,
		},
	}
}

// envContext holds the shared inputs every worker job and the container app need.
type envContext struct {
	env                         string
	resourceGroupName           pulumi.StringOutput
	environmentID               pulumi.StringOutput
	acrLoginServer              pulumi.StringOutput
	acrPullIdentityID           pulumi.StringOutput
	cosmosDataIdentityID        pulumi.StringOutput
	cosmosDataIdentityClientID  pulumi.StringOutput
	backupIdentityID            pulumi.StringOutput
	backupIdentityClientID      pulumi.StringOutput
	postgresServerFqdn          pulumi.StringOutput
	appInsightsConnectionString pulumi.StringOutput
	acsConnectionString         pulumi.StringOutput
	apnsAuthKey                 pulumi.StringOutput
	appStoreServerAPIKey        pulumi.StringOutput
	appStoreServerAPIKeyID      string
	appStoreServerAPIIssuerID   string
	apnsUseSandbox              string
	fcmProjectID                string
	fcmServiceAccountJSON       pulumi.StringOutput
	auth0Domain                 string
	auth0M2mClientID            pulumi.StringOutput
	auth0M2mClientSecret        pulumi.StringOutput
	subscriptionWebhooks        *pulumi.StringOutput
	taggingEnabled              bool
	subscriptionLedgerMode      string
	stripe                      stripeSettings
	play                        playSettings
	tags                        pulumi.StringMap
}

func runEnvironmentStack(ctx *pulumi.Context, conf *config.Config, env string, tags pulumi.StringMap) error {
	frontendDomain := conf.Require("frontendDomain")
	apiDomain := conf.Require("apiDomain")
	// Optional public share-page host, bound as a second custom domain on the API app. Empty
	// skips the cert and binding.
	shareDomain := conf.Get("shareDomain")
	auth0Domain := conf.Require("auth0Domain")
	// CI OIDC identity (the town-crier-github-actions service principal) object ID. Granted
	// Storage Blob Data Contributor on the blob storage account below. Same principal the
	// shared stack grants AcrPush; supplied via config because it's an external app reg.
	ciServicePrincipalID := conf.Require("ciServicePrincipalId")
	auth0Audience := conf.Require("auth0Audience")
	customDomainPhase := 2
	if v, err := conf.TryInt("customDomainPhase"); err == nil {
		customDomainPhase = v
	}
	adminAPIKey := conf.RequireSecret("adminApiKey")
	// Build key the Go endpoint validates for the gated SEO routes.
	siteBuildKey := conf.RequireSecret("siteBuildKey")
	auth0M2mClientID := conf.RequireSecret("auth0M2mClientId")
	auth0M2mClientSecret := conf.RequireSecret("auth0M2mClientSecret")
	// ACA rejects empty secret values, so the secret and env var exist only when the key is set.
	var subscriptionWebhooks *pulumi.StringOutput
	if conf.Get("subscriptionWebhooks") != "" {
		v := conf.RequireSecret("subscriptionWebhooks")
		subscriptionWebhooks = &v
	}

	// APNs (Apple Push Notification service). AuthKey is the .p8 PEM contents (secret).
	// UseSandbox derives from the env: dev hits api.sandbox.push.apple.com.
	apnsAuthKey := conf.RequireSecret("apnsAuthKey")
	apnsUseSandbox := "false"
	if env == "dev" {
		apnsUseSandbox = "true"
	}

	appStoreServerAPIKey := conf.RequireSecret("appStoreServerAPIKey")
	appStoreServerAPIKeyID := conf.Require("appStoreServerAPIKeyID")
	appStoreServerAPIIssuerID := conf.Require("appStoreServerAPIIssuerID")

	// FCM (Firebase Cloud Messaging) for Android push. ServiceAccountJSON is the full
	// service-account key JSON (secret, mirrors how apnsAuthKey carries the .p8); ProjectID is
	// plain per-stack config. Both stacks target the same Firebase project — FCM has no sandbox
	// concept, so there is no dev/prod split here (unlike apnsUseSandbox).
	fcmProjectID := conf.Require("fcmProjectId")
	fcmServiceAccountJSON := conf.RequireSecret("fcmServiceAccountJson")

	subscriptionLedgerMode := conf.Require("subscriptionLedgerMode")

	stripe, err := loadStripeSettings(conf, frontendDomain)
	if err != nil {
		return err
	}
	play, err := loadPlaySettings(conf, env)
	if err != nil {
		return err
	}

	shared, err := pulumi.NewStackReference(ctx, "AmyDe/town-crier/shared", nil)
	if err != nil {
		return err
	}
	acrLoginServer := shared.GetStringOutput(pulumi.String("containerRegistryLoginServer"))
	acrPullIdentityID := shared.GetStringOutput(pulumi.String("acrPullIdentityId"))
	containerAppsEnvironmentID := shared.GetStringOutput(pulumi.String("containerAppsEnvironmentId"))
	cosmosDataIdentityID := shared.GetStringOutput(pulumi.String("cosmosDataIdentityId"))
	cosmosDataIdentityClientID := shared.GetStringOutput(pulumi.String("cosmosDataIdentityClientId"))
	appInsightsConnectionString := shared.GetStringOutput(pulumi.String("appInsightsConnectionString"))
	acsConnectionString := shared.GetStringOutput(pulumi.String("acsConnectionString"))
	sharedResourceGroupName := shared.GetStringOutput(pulumi.String("resourceGroupName"))
	// Extract the CAE name from its resource ID to avoid requiring a shared stack deploy
	// before the env stack can preview.
	containerAppsEnvironmentName := containerAppsEnvironmentID.ApplyT(func(id string) string {
		segments := strings.Split(id, "/")
		return segments[len(segments)-1]
	}).(pulumi.StringOutput)

	resourceGroup, err := resources.NewResourceGroup(ctx, ResourceGroupName(env), &resources.ResourceGroupArgs{
		ResourceGroupName: pulumi.String(ResourceGroupName(env)),
		Tags:              tags,
	})
	if err != nil {
		return err
	}

	// An Azure managed certificate cannot issue or renew for the api host: the record is
	// proxied by Cloudflare, so the CNAME points at an intermediate value, and the ingress
	// admits Cloudflare ranges only, so DigiCert cannot fetch the validation token. Both api
	// managed certs silently failed renewal and expired. The origin serves a Cloudflare
	// Origin CA certificate instead, which Cloudflare trusts under Full (strict). It is
	// uploaded to the shared environment out of band (the private key is not in this repo)
	// and looked up here by name.
	var apiCert app.LookupCertificateResultOutput
	if customDomainPhase >= 2 {
		apiCert = app.LookupCertificateOutput(ctx, app.LookupCertificateOutputArgs{
			CertificateName:   pulumi.String(apiOriginCertName),
			EnvironmentName:   containerAppsEnvironmentName,
			ResourceGroupName: sharedResourceGroupName,
		})
	}

	// The Go app owns the api custom domain unconditionally. Phase >= 2 binds with
	// SniEnabled; phase 1 uses an empty list so Azure can validate the hostname first.
	goApiCustomDomains := app.CustomDomainArray{}
	if customDomainPhase >= 2 {
		goApiCustomDomains = app.CustomDomainArray{
			&app.CustomDomainArgs{
				Name:          pulumi.String(apiDomain),
				CertificateId: apiCert.Id(),
				BindingType:   app.BindingTypeSniEnabled,
			},
		}
	}

	// The share host is a second custom domain on the API app, so one app serves JSON on api
	// and HTML on share. A managed cert cannot renew behind the Cloudflare proxy (see above).
	// Phase 1 registers the hostname with the binding disabled, so Azure validates domain
	// ownership first. Phase 2 binds the Origin CA certificate. Unset shareDomain skips both.
	sharePhase := 1
	if v, err := conf.TryInt("sharePhase"); err == nil {
		sharePhase = v
	}
	if shareDomain != "" {
		if sharePhase >= 2 {
			shareCert := app.LookupCertificateOutput(ctx, app.LookupCertificateOutputArgs{
				CertificateName:   pulumi.String(shareOriginCertName),
				EnvironmentName:   containerAppsEnvironmentName,
				ResourceGroupName: sharedResourceGroupName,
			})
			goApiCustomDomains = append(goApiCustomDomains, &app.CustomDomainArgs{
				Name:          pulumi.String(shareDomain),
				CertificateId: shareCert.Id(),
				BindingType:   app.BindingTypeSniEnabled,
			})
		} else {
			goApiCustomDomains = append(goApiCustomDomains, &app.CustomDomainArgs{
				Name:        pulumi.String(shareDomain),
				BindingType: app.BindingTypeDisabled,
			})
		}
	}

	ec := envContext{
		env:                        env,
		resourceGroupName:          resourceGroup.Name,
		environmentID:              containerAppsEnvironmentID,
		acrLoginServer:             acrLoginServer,
		acrPullIdentityID:          acrPullIdentityID,
		cosmosDataIdentityID:       cosmosDataIdentityID,
		cosmosDataIdentityClientID: cosmosDataIdentityClientID,
		backupIdentityID:           shared.GetStringOutput(pulumi.String("backupReaderIdentityId")),
		backupIdentityClientID:     shared.GetStringOutput(pulumi.String("backupReaderIdentityClientId")),
		// Postgres FQDN threaded through so the worker-job path (createWorkerJob /
		// addGoWorkerEnv, which only receives ec) can build the prod Postgres connection
		// env. The API container reaches `shared` directly, so it doesn't need this.
		postgresServerFqdn:          shared.GetStringOutput(pulumi.String("postgresServerFqdn")),
		appInsightsConnectionString: appInsightsConnectionString,
		acsConnectionString:         acsConnectionString,
		apnsAuthKey:                 apnsAuthKey,
		apnsUseSandbox:              apnsUseSandbox,
		appStoreServerAPIKey:        appStoreServerAPIKey,
		appStoreServerAPIKeyID:      appStoreServerAPIKeyID,
		appStoreServerAPIIssuerID:   appStoreServerAPIIssuerID,
		fcmProjectID:                fcmProjectID,
		fcmServiceAccountJSON:       fcmServiceAccountJSON,
		auth0Domain:                 auth0Domain,
		auth0M2mClientID:            auth0M2mClientID,
		auth0M2mClientSecret:        auth0M2mClientSecret,
		subscriptionWebhooks:        subscriptionWebhooks,
		taggingEnabled:              conf.GetBool("taggingEnabled"),
		subscriptionLedgerMode:      subscriptionLedgerMode,
		stripe:                      stripe,
		play:                        play,
		tags:                        tags,
	}

	// Dev-only: Postgres database for town_crier_dev on the shared Flexible Server. The dev API
	// authenticates via Entra managed identity using a runtime token (no stored password).
	//
	// town_crier_prod is intentionally NOT declared here: it was provisioned data-plane, and
	// bringing it under Pulumi management (a prod NewDatabase + `pulumi import`) is deferred so a
	// merge cannot try to (re)create the live prod DB.
	if env == "dev" {
		postgresServerName := shared.GetStringOutput(pulumi.String("postgresServerName"))

		_, err = dbforpostgresql.NewDatabase(ctx, fmt.Sprintf("psql-db-town-crier-%s", env), &dbforpostgresql.DatabaseArgs{
			DatabaseName:      pulumi.String("town_crier_dev"),
			ResourceGroupName: sharedResourceGroupName,
			ServerName:        postgresServerName,
			Charset:           pulumi.String("UTF8"),
			Collation:         pulumi.String("en_US.utf8"),
		}, pulumi.Protect(true))
		if err != nil {
			return err
		}
	}

	secrets := app.SecretArray{
		&app.SecretArgs{Name: pulumi.String("auth0-m2m-client-id"), Value: auth0M2mClientID},
		&app.SecretArgs{Name: pulumi.String("auth0-m2m-client-secret"), Value: auth0M2mClientSecret},
		// Admin key the Go X-Admin-Key gate validates for /v1/admin requests.
		&app.SecretArgs{Name: pulumi.String("admin-api-key"), Value: adminAPIKey},
		// Build key the Go gate validates for the SEO endpoints.
		&app.SecretArgs{Name: pulumi.String("site-build-key"), Value: siteBuildKey},
	}
	if subscriptionWebhooks != nil {
		secrets = append(secrets, &app.SecretArgs{Name: pulumi.String("subscription-webhooks"), Value: *subscriptionWebhooks})
	}
	secrets = append(secrets, stripe.secrets()...)
	secrets = append(secrets, play.secrets()...)

	apiEnvVars := app.EnvironmentVarArray{
		app.EnvironmentVarArgs{Name: pulumi.String("OTEL_SERVICE_NAME"), Value: pulumi.String(ImageRepoAPI)},
		app.EnvironmentVarArgs{Name: pulumi.String("APPLICATIONINSIGHTS_CONNECTION_STRING"), Value: appInsightsConnectionString},
		app.EnvironmentVarArgs{Name: pulumi.String("AZURE_CLIENT_ID"), Value: cosmosDataIdentityClientID},
		app.EnvironmentVarArgs{Name: pulumi.String("AUTH0_DOMAIN"), Value: pulumi.String(auth0Domain)},
		app.EnvironmentVarArgs{Name: pulumi.String("AUTH0_AUDIENCE"), Value: pulumi.String(auth0Audience)},
		app.EnvironmentVarArgs{Name: pulumi.String("CORS_ALLOWED_ORIGINS"), Value: pulumi.String(fmt.Sprintf("https://%s", frontendDomain))},
		app.EnvironmentVarArgs{Name: pulumi.String("AUTH0_M2M_CLIENT_ID"), SecretRef: pulumi.String("auth0-m2m-client-id"), Value: pulumi.String("")},
		app.EnvironmentVarArgs{Name: pulumi.String("AUTH0_M2M_CLIENT_SECRET"), SecretRef: pulumi.String("auth0-m2m-client-secret"), Value: pulumi.String("")},
		app.EnvironmentVarArgs{Name: pulumi.String("ADMIN_API_KEY"), SecretRef: pulumi.String("admin-api-key"), Value: pulumi.String("")},
		app.EnvironmentVarArgs{Name: pulumi.String("POLLING_ENABLED_DEFAULT"), Value: pulumi.String(pollingEnabledDefault(env))},
		app.EnvironmentVarArgs{Name: pulumi.String("SUBSCRIPTION_LEDGER_MODE"), Value: pulumi.String(subscriptionLedgerMode)},
		app.EnvironmentVarArgs{Name: pulumi.String("SITE_BUILD_KEY"), SecretRef: pulumi.String("site-build-key"), Value: pulumi.String("")},
		// Computed from env (the account name is deterministic) to avoid depending on the storage
		// account, which is created later in this stack.
		app.EnvironmentVarArgs{Name: pulumi.String("SHARE_CARDS_BLOB_URL"), Value: pulumi.String(fmt.Sprintf("https://sttowncrier%s.blob.core.windows.net", env))},
	}
	if subscriptionWebhooks != nil {
		apiEnvVars = append(apiEnvVars, app.EnvironmentVarArgs{Name: pulumi.String("SUBSCRIPTION_WEBHOOKS"), SecretRef: pulumi.String("subscription-webhooks"), Value: pulumi.String("")})
	}
	apiEnvVars = append(apiEnvVars, stripe.envVars()...)
	apiEnvVars = append(apiEnvVars, play.envVars()...)
	// AZURE_CLIENT_ID, set above, doubles as the identity for the Entra MI token fetch.
	apiEnvVars = append(apiEnvVars,
		app.EnvironmentVarArgs{Name: pulumi.String("POSTGRES_HOST"), Value: shared.GetStringOutput(pulumi.String("postgresServerFqdn"))},
		app.EnvironmentVarArgs{Name: pulumi.String("POSTGRES_DB"), Value: pulumi.String("town_crier_" + env)},
		app.EnvironmentVarArgs{Name: pulumi.String("POSTGRES_USER"), Value: pulumi.String("towncrier_api")},
		app.EnvironmentVarArgs{Name: pulumi.String("POSTGRES_SSLMODE"), Value: pulumi.String("require")},
		app.EnvironmentVarArgs{Name: pulumi.String("POSTGRES_AUTH"), Value: pulumi.String("azure-managed-identity")},
	)
	if env == "dev" {
		// Accept Sandbox StoreKit transactions on dev: TestFlight builds route to the dev
		// API (api-dev) and TestFlight purchases carry environment="Sandbox". Without this,
		// APPLE_ENVIRONMENT falls back to the code default "Production" only and the verify
		// handler rejects every TestFlight purchase, so pro features never unlock.
		// Prod deliberately stays Production-only (omits this var) so a sandbox tester cannot
		// self-grant a paid tier against production.
		apiEnvVars = append(apiEnvVars,
			app.EnvironmentVarArgs{Name: pulumi.String("APPLE_ENVIRONMENT"), Value: pulumi.String("Sandbox,Production")},
		)
	}

	// The placeholder quickstart image listens on 80, so the first revision stays unhealthy
	// until CD pushes the real town-crier-api-go image.
	configuration := &app.ConfigurationArgs{
		// Single in prod; Multiple in dev (pr-gate stages per-PR revisions).
		ActiveRevisionsMode: pulumi.String(string(app.ActiveRevisionsModeMultiple)),
		Ingress: &app.IngressArgs{
			External:      pulumi.Bool(true),
			TargetPort:    pulumi.Int(apiContainerPort),
			Transport:     pulumi.String(string(app.IngressTransportMethodHttp)),
			Traffic:       apiIngressTraffic(),
			CustomDomains: goApiCustomDomains,
			// Lock the *.azurecontainerapps.io origin to Cloudflare IPv4 ranges so it can
			// only be reached via the Cloudflare proxy, not bypassed directly.
			IpSecurityRestrictions: cloudflareIngressIPRestrictions(),
		},
		Registries:       acrRegistryCredentials(acrLoginServer, acrPullIdentityID),
		Secrets:          secrets,
		IdentitySettings: app.IdentitySettingsArray{},
		TargetLabel:      pulumi.String(""),
	}
	minReplicas := 0
	if env == "prod" {
		configuration.ActiveRevisionsMode = pulumi.String(string(app.ActiveRevisionsModeSingle))
		minReplicas = 1
	} else {
		// MaxInactiveRevisions only applies to Multiple mode (caps ACR storage growth
		// from staged PR revisions); omit it under Single.
		configuration.MaxInactiveRevisions = pulumi.Int(5)
	}

	_, err = app.NewContainerApp(ctx, ContainerAppAPIName(env), &app.ContainerAppArgs{
		ContainerAppName:     pulumi.String(ContainerAppAPIName(env)),
		ResourceGroupName:    resourceGroup.Name,
		ManagedEnvironmentId: containerAppsEnvironmentID,
		Configuration:        configuration,
		Identity: &app.ManagedServiceIdentityArgs{
			Type: pulumi.String(string(app.ManagedServiceIdentityTypeUserAssigned)),
			UserAssignedIdentities: pulumi.StringArray{
				acrPullIdentityID,
				cosmosDataIdentityID,
			},
		},
		Template: &app.TemplateArgs{
			Containers: app.ContainerArray{
				&app.ContainerArgs{
					Name:  pulumi.String("api-go"),
					Image: pulumi.String("mcr.microsoft.com/k8se/quickstart:latest"),
					Resources: &app.ContainerResourcesArgs{
						Cpu:    pulumi.Float64(containerCpu),
						Memory: pulumi.String(containerMemory),
					},
					Env: apiEnvVars,
					// Without explicit probes ACA falls back to a TCP check that only proves the port is open.
					Probes: apiHealthProbes(),
				},
			},
			Scale: &app.ScaleArgs{
				// Keep one warm replica only for PROD to skip the ~15s ACA cold start.
				MinReplicas: pulumi.Int(minReplicas),
				MaxReplicas: pulumi.Int(1),
			},
		},
		Tags: tags,
	}, pulumi.IgnoreChanges([]string{"template.containers[0].image", "template.revisionSuffix"}))
	if err != nil {
		return err
	}

	// Hourly poll job: the run loop paces itself against the daily call budget (POLLING.md).
	if err = createWorkerJob(ctx, ec, "poll", "0 * * * *", 3600, "poll"); err != nil {
		return err
	}

	if err = createWorkerJob(ctx, ec, "digest", "0 7-20 * * *", 600, "digest"); err != nil {
		return err
	}
	if err = createWorkerJob(ctx, ec, "digest-hourly", "0 * * * *", 300, "hourly-digest"); err != nil {
		return err
	}
	// Dormant account cleanup — daily at 03:30 UTC. Cascades UK GDPR Art.5(1)(e) erasure.
	if err = createWorkerJob(ctx, ec, "dormant-cleanup", "30 3 * * *", 600, "dormant-cleanup"); err != nil {
		return err
	}
	// Subscription sweep — daily at 04:30 UTC, offset an hour from dormant-cleanup so the two
	// full-scan jobs don't contend.
	if err = createWorkerJob(ctx, ec, "subscription-sweep", "30 4 * * *", 600, "subscription-sweep"); err != nil {
		return err
	}
	if err = createWorkerJob(ctx, ec, "appstore-reconcile", "15 */6 * * *", 600, "appstore-reconcile"); err != nil {
		return err
	}
	if err = createWorkerJob(ctx, ec, "stripe-reconcile", "30 3 * * *", 600, "stripe-reconcile"); err != nil {
		return err
	}
	if err = createWorkerJob(ctx, ec, "play-reconcile", "45 */6 * * *", 600, "play-reconcile"); err != nil {
		return err
	}
	// pg-purge — daily at 02:00 UTC. Enforces the 90-day Notifications and 180-day
	// DeviceRegistrations retention.
	if err = createWorkerJob(ctx, ec, "pg-purge", "0 2 * * *", 600, "pg-purge"); err != nil {
		return err
	}
	if err = createWorkerJob(ctx, ec, "pg-backup", "15 5 * * *", 600, "pg-backup"); err != nil {
		return err
	}
	// Dev and prod share one Postgres server, so their catalog rebuilds must not overlap.
	seoCatalogCron := "20 2 * * *"
	if env == "dev" {
		seoCatalogCron = "50 2 * * *"
	}
	if err = createWorkerJob(ctx, ec, "seo-catalog", seoCatalogCron, 1800, "seo-catalog"); err != nil {
		return err
	}

	if err = createWorkerJob(ctx, ec, "thin-load", manualTrigger, 7200, "application-locations-load"); err != nil {
		return err
	}
	if err = createWorkerJob(ctx, ec, "thin-reconcile-all", manualTrigger, 7200, "application-locations-reconcile-all"); err != nil {
		return err
	}
	if err = createWorkerJob(ctx, ec, "thin-reconcile", "30 10 * * *", 3600, "application-locations-reconcile"); err != nil {
		return err
	}

	if err = createWorkerJob(ctx, ec, "ledger-backfill", manualTrigger, 600, "subscription-ledger-backfill"); err != nil {
		return err
	}

	staticWebApp, err := web.NewStaticSite(ctx, StaticWebAppName(env), &web.StaticSiteArgs{
		Name:              pulumi.String(StaticWebAppName(env)),
		ResourceGroupName: resourceGroup.Name,
		Location:          pulumi.String("westeurope"),
		Sku: &web.SkuDescriptionArgs{
			Name: pulumi.String("Free"),
			Tier: pulumi.String("Free"),
		},
		BuildProperties: &web.StaticSiteBuildPropertiesArgs{
			AppLocation:    pulumi.String("/"),
			OutputLocation: pulumi.String(""),
		},
		Tags: tags,
	}, pulumi.IgnoreChanges([]string{"branch", "provider", "repositoryUrl"}))
	if err != nil {
		return err
	}

	// Static Web App Custom Domain. Apex domains require TXT validation; subdomains use the
	// default CNAME delegation.
	isApexDomain := len(strings.Split(frontendDomain, ".")) == 2
	swaCustomDomainArgs := &web.StaticSiteCustomDomainArgs{
		Name:              staticWebApp.Name,
		DomainName:        pulumi.String(frontendDomain),
		ResourceGroupName: resourceGroup.Name,
	}
	if isApexDomain {
		swaCustomDomainArgs.ValidationMethod = pulumi.String("dns-txt-token")
	}
	_, err = web.NewStaticSiteCustomDomain(ctx, fmt.Sprintf("swa-domain-%s", env), swaCustomDomainArgs)
	if err != nil {
		return err
	}

	err = createBlobStorage(ctx, env, resourceGroup.Name, ciServicePrincipalID,
		shared.GetStringOutput(pulumi.String("cosmosDataIdentityPrincipalId")), tags)
	if err != nil {
		return err
	}

	taggingEvalPrincipalID := ""
	if env == "dev" {
		taggingEvalPrincipalID = conf.Require("taggingEvalPrincipalId")
	}
	err = createTagging(ctx, env, resourceGroup.Name,
		shared.GetStringOutput(pulumi.String("cosmosDataIdentityPrincipalId")), taggingEvalPrincipalID,
		shared.GetStringOutput(pulumi.String("alertEmail")), tags)
	if err != nil {
		return err
	}

	err = createBackupStorage(ctx, env, resourceGroup.Name,
		shared.GetStringOutput(pulumi.String("backupReaderIdentityPrincipalId")), tags)
	if err != nil {
		return err
	}

	ctx.Export("resourceGroupName", resourceGroup.Name)
	ctx.Export("staticWebAppName", staticWebApp.Name)

	return nil
}

// manualTrigger is the cronExpression value that makes createWorkerJob create a Manual-trigger job.
const manualTrigger = ""

const (
	backupWorkerMode    = "pg-backup"
	backupPostgresUser  = "towncrier_backup_reader"
	backupContainerName = "pg-backups"
	backupRetentionDays = 30

	// Storage Blob Data Contributor: data-plane read and write of blobs.
	storageBlobDataContributorRoleID = "ba92f5b4-2d11-453d-a403-e96b0029c9fe"
)

// createWorkerJob creates a Container Apps Job for a background worker. It is Schedule-triggered
// unless cronExpression is manualTrigger.
//
// The pg-backup mode runs as the backup identity with no application secrets, so a bug or leak
// there reaches neither the API's data identity nor ACS, APNs or Auth0.
func createWorkerJob(ctx *pulumi.Context, ec envContext, nameSuffix, cronExpression string, replicaTimeout int, workerMode string) error {
	isBackup := workerMode == backupWorkerMode
	dataIdentityID, dataIdentityClientID := ec.cosmosDataIdentityID, ec.cosmosDataIdentityClientID
	if isBackup {
		dataIdentityID, dataIdentityClientID = ec.backupIdentityID, ec.backupIdentityClientID
	}
	envVars := app.EnvironmentVarArray{
		app.EnvironmentVarArgs{Name: pulumi.String("OTEL_SERVICE_NAME"), Value: pulumi.String(ImageRepoWorker)},
		app.EnvironmentVarArgs{Name: pulumi.String("WORKER_MODE"), Value: pulumi.String(workerMode)},
		app.EnvironmentVarArgs{Name: pulumi.String("AZURE_CLIENT_ID"), Value: dataIdentityClientID},
		app.EnvironmentVarArgs{Name: pulumi.String("APPLICATIONINSIGHTS_CONNECTION_STRING"), Value: ec.appInsightsConnectionString},
	}
	envVars = addGoWorkerEnv(envVars, ec, workerMode)

	secrets := workerSecrets(ec, workerMode)

	configuration := &app.JobConfigurationArgs{
		ReplicaTimeout: pulumi.Int(replicaTimeout),
		Registries:     acrRegistryCredentials(ec.acrLoginServer, ec.acrPullIdentityID),
		Secrets:        secrets,
	}

	if isBackup {
		configuration.ReplicaRetryLimit = pulumi.Int(0)
	}

	if cronExpression == manualTrigger {
		configuration.TriggerType = pulumi.String(string(app.TriggerTypeManual))
		configuration.ManualTriggerConfig = &app.JobConfigurationManualTriggerConfigArgs{
			Parallelism:            pulumi.Int(1),
			ReplicaCompletionCount: pulumi.Int(1),
		}
	} else {
		configuration.TriggerType = pulumi.String(string(app.TriggerTypeSchedule))
		configuration.ScheduleTriggerConfig = &app.JobConfigurationScheduleTriggerConfigArgs{
			CronExpression:         pulumi.String(cronExpression),
			Parallelism:            pulumi.Int(1),
			ReplicaCompletionCount: pulumi.Int(1),
		}
	}

	jobIdentities := pulumi.StringArray{
		ec.acrPullIdentityID,
		dataIdentityID,
	}

	_, err := app.NewJob(ctx, fmt.Sprintf("job-tc-%s-%s", nameSuffix, ec.env), &app.JobArgs{
		JobName:           pulumi.String(fmt.Sprintf("job-tc-%s-%s", nameSuffix, ec.env)),
		ResourceGroupName: ec.resourceGroupName,
		EnvironmentId:     ec.environmentID,
		Configuration:     configuration,
		Identity: &app.ManagedServiceIdentityArgs{
			Type:                   pulumi.String(string(app.ManagedServiceIdentityTypeUserAssigned)),
			UserAssignedIdentities: jobIdentities,
		},
		Template: &app.JobTemplateArgs{
			Containers: app.ContainerArray{
				&app.ContainerArgs{
					Name:  pulumi.String("worker"),
					Image: pulumi.String("mcr.microsoft.com/k8se/quickstart:latest"),
					Resources: &app.ContainerResourcesArgs{
						Cpu:    pulumi.Float64(containerCpu),
						Memory: pulumi.String(containerMemory),
					},
					Env: envVars,
				},
			},
		},
		Tags: ec.tags,
	}, pulumi.IgnoreChanges([]string{"template.containers[0].image"}))
	return err
}

// workerSecrets declares the Container Apps secrets that addGoWorkerEnv refers to.
func workerSecrets(ec envContext, workerMode string) app.SecretArray {
	secrets := app.SecretArray{}
	if workerMode != backupWorkerMode {
		secrets = append(secrets,
			&app.SecretArgs{Name: pulumi.String("acs-connection-string"), Value: ec.acsConnectionString},
			&app.SecretArgs{Name: pulumi.String("apns-auth-key"), Value: ec.apnsAuthKey},
			&app.SecretArgs{Name: pulumi.String("fcm-service-account"), Value: ec.fcmServiceAccountJSON},
		)
	}
	if needsAuth0M2M(ec, workerMode) {
		secrets = append(secrets,
			&app.SecretArgs{Name: pulumi.String("auth0-m2m-client-id"), Value: ec.auth0M2mClientID},
			&app.SecretArgs{Name: pulumi.String("auth0-m2m-client-secret"), Value: ec.auth0M2mClientSecret},
		)
	}
	if workerMode == appStoreReconcileMode {
		secrets = append(secrets, &app.SecretArgs{Name: pulumi.String("appstore-server-api-key"), Value: ec.appStoreServerAPIKey})
	}
	if needsOwnerWebhooks(ec, workerMode) {
		secrets = append(secrets, &app.SecretArgs{Name: pulumi.String("subscription-webhooks"), Value: *ec.subscriptionWebhooks})
	}
	if usesBilling(ec, workerMode) {
		secrets = append(secrets, ec.stripe.secrets()...)
	}
	// Account erasure must reach Stripe even while billing is off.
	if workerMode == "dormant-cleanup" {
		secrets = append(secrets, ec.stripe.secretKeySecrets()...)
	}
	// Account erasure must reach Google even while Play billing is off.
	if workerMode == playReconcileMode || workerMode == "dormant-cleanup" {
		secrets = append(secrets, ec.play.secrets()...)
	}
	return secrets
}

// addGoWorkerEnv appends the Go worker's env vars. The consumer
// is api-go/internal/platform/config.go.
func addGoWorkerEnv(envVars app.EnvironmentVarArray, ec envContext, workerMode string) app.EnvironmentVarArray {
	// AZURE_CLIENT_ID, set on every worker job by createWorkerJob, doubles as the identity for the
	// Entra MI token fetch.
	postgresUser := "towncrier_api"
	if workerMode == backupWorkerMode {
		postgresUser = backupPostgresUser
	}
	envVars = append(envVars,
		app.EnvironmentVarArgs{Name: pulumi.String("POSTGRES_HOST"), Value: ec.postgresServerFqdn},
		app.EnvironmentVarArgs{Name: pulumi.String("POSTGRES_DB"), Value: pulumi.String("town_crier_" + ec.env)},
		app.EnvironmentVarArgs{Name: pulumi.String("POSTGRES_USER"), Value: pulumi.String(postgresUser)},
		app.EnvironmentVarArgs{Name: pulumi.String("POSTGRES_SSLMODE"), Value: pulumi.String("require")},
		app.EnvironmentVarArgs{Name: pulumi.String("POSTGRES_AUTH"), Value: pulumi.String("azure-managed-identity")},
	)

	if workerMode == backupWorkerMode {
		envVars = append(envVars,
			app.EnvironmentVarArgs{Name: pulumi.String("BACKUP_BLOB_URL"), Value: pulumi.String(BackupBlobURL(ec.env))},
			app.EnvironmentVarArgs{Name: pulumi.String("BACKUP_CONTAINER"), Value: pulumi.String(backupContainerName)},
		)
	}

	if workerMode == "poll" {
		envVars = append(envVars, pollJobEnv(ec.env)...)
		envVars = append(envVars,
			app.EnvironmentVarArgs{Name: pulumi.String("TAGGING_ENABLED"), Value: pulumi.String(strconv.FormatBool(ec.taggingEnabled))},
			app.EnvironmentVarArgs{Name: pulumi.String("TAGGING_ENDPOINT"), Value: pulumi.String(taggingEndpoint(ec.env))},
			app.EnvironmentVarArgs{Name: pulumi.String("TAGGING_DEPLOYMENT"), Value: pulumi.String(taggingDeploymentName)},
			app.EnvironmentVarArgs{Name: pulumi.String("TAGGING_REASONING_EFFORT"), Value: pulumi.String("low")},
		)
	}

	// APNs push: poll sends the instant new-application / decision alerts; digest /
	// hourly-digest send the weekly digest push. Without these env vars buildPushSender falls
	// back to the NoOp sender and silently drops every push.
	if workerMode == "poll" || workerMode == "digest" || workerMode == "hourly-digest" {
		envVars = append(envVars,
			app.EnvironmentVarArgs{Name: pulumi.String("APNS_ENABLED"), Value: pulumi.String("true")},
			app.EnvironmentVarArgs{Name: pulumi.String("APNS_AUTH_KEY"), SecretRef: pulumi.String("apns-auth-key"), Value: pulumi.String("")},
			app.EnvironmentVarArgs{Name: pulumi.String("APNS_KEY_ID"), Value: pulumi.String("L2J5PQASN5")},
			app.EnvironmentVarArgs{Name: pulumi.String("APNS_TEAM_ID"), Value: pulumi.String("4574VQ7N2X")},
			app.EnvironmentVarArgs{Name: pulumi.String("APNS_BUNDLE_ID"), Value: pulumi.String(apnsBundleID)},
			app.EnvironmentVarArgs{Name: pulumi.String("APNS_USE_SANDBOX"), Value: pulumi.String(ec.apnsUseSandbox)},
		)
	}

	// FCM push to Android devices. Without these env vars buildPlatformDispatcher falls back to
	// the FCM NoOp sender (APNs delivery unaffected).
	if workerMode == "poll" || workerMode == "digest" || workerMode == "hourly-digest" {
		envVars = append(envVars,
			app.EnvironmentVarArgs{Name: pulumi.String("FCM_ENABLED"), Value: pulumi.String("true")},
			app.EnvironmentVarArgs{Name: pulumi.String("FCM_PROJECT_ID"), Value: pulumi.String(ec.fcmProjectID)},
			app.EnvironmentVarArgs{Name: pulumi.String("FCM_SERVICE_ACCOUNT_JSON"), SecretRef: pulumi.String("fcm-service-account"), Value: pulumi.String("")},
		)
	}

	// poll sends email only to tell a user that their webhook is switched off. Without ACS it
	// silently falls back to the NoOp sender.
	if workerMode == "poll" || workerMode == "digest" || workerMode == "hourly-digest" {
		envVars = append(envVars,
			app.EnvironmentVarArgs{Name: pulumi.String("ACS_CONNECTION_STRING"), SecretRef: pulumi.String("acs-connection-string"), Value: pulumi.String("")},
		)
	}

	if needsAuth0M2M(ec, workerMode) {
		envVars = append(envVars,
			app.EnvironmentVarArgs{Name: pulumi.String("AUTH0_DOMAIN"), Value: pulumi.String(ec.auth0Domain)},
			app.EnvironmentVarArgs{Name: pulumi.String("AUTH0_M2M_CLIENT_ID"), SecretRef: pulumi.String("auth0-m2m-client-id"), Value: pulumi.String("")},
			app.EnvironmentVarArgs{Name: pulumi.String("AUTH0_M2M_CLIENT_SECRET"), SecretRef: pulumi.String("auth0-m2m-client-secret"), Value: pulumi.String("")},
		)
	}

	if workerMode == "subscription-sweep" || workerMode == appStoreReconcileMode || workerMode == stripeReconcileMode || workerMode == playReconcileMode {
		envVars = append(envVars,
			app.EnvironmentVarArgs{Name: pulumi.String("SUBSCRIPTION_LEDGER_MODE"), Value: pulumi.String(ec.subscriptionLedgerMode)},
		)
	}

	if workerMode == "appstore-reconcile" {
		appStoreEnvironment := "Production"
		if ec.env == "dev" {
			appStoreEnvironment = "Sandbox"
		}
		envVars = append(envVars,
			app.EnvironmentVarArgs{Name: pulumi.String("APPSTORE_RECONCILE_ENABLED"), Value: pulumi.String("true")},
			app.EnvironmentVarArgs{Name: pulumi.String("APPSTORE_SERVER_API_KEY"), SecretRef: pulumi.String("appstore-server-api-key"), Value: pulumi.String("")},
			app.EnvironmentVarArgs{Name: pulumi.String("APPSTORE_SERVER_API_KEY_ID"), Value: pulumi.String(ec.appStoreServerAPIKeyID)},
			app.EnvironmentVarArgs{Name: pulumi.String("APPSTORE_SERVER_API_ISSUER_ID"), Value: pulumi.String(ec.appStoreServerAPIIssuerID)},
			app.EnvironmentVarArgs{Name: pulumi.String("APPSTORE_SERVER_API_ENVIRONMENT"), Value: pulumi.String(appStoreEnvironment)},
			app.EnvironmentVarArgs{Name: pulumi.String("APPSTORE_RECONCILE_APPLY_ENABLED"), Value: pulumi.String("false")},
			app.EnvironmentVarArgs{Name: pulumi.String("APPSTORE_RECONCILE_LOOKBACK_HOURS"), Value: pulumi.String("30")},
		)
	}

	if needsOwnerWebhooks(ec, workerMode) {
		envVars = append(envVars,
			app.EnvironmentVarArgs{Name: pulumi.String("SUBSCRIPTION_WEBHOOKS"), SecretRef: pulumi.String("subscription-webhooks"), Value: pulumi.String("")},
		)
	}

	if usesBilling(ec, workerMode) {
		envVars = append(envVars, ec.stripe.envVars()...)
	}
	if workerMode == "dormant-cleanup" {
		envVars = append(envVars, ec.stripe.secretKeyEnv()...)
		envVars = append(envVars, ec.play.erasureEnv()...)
	}
	if workerMode == playReconcileMode {
		envVars = append(envVars, ec.play.envVars()...)
	}

	return envVars
}

// pollSettings returns the poll job's PlanIt, pacing and notifier settings for env. Dev differs
// from prod only by the single-authority filter, its share of the call budget, the oracle and
// the full-read age used during the dev trial.
func pollSettings(env string) map[string]string {
	dailyCap, dayAllowance, fullReadMaxAge := prodPollingDailyCallCap, prodPollingDayAllowance, prodPollingFullReadMaxAgeDays
	if env == "dev" {
		dailyCap, dayAllowance, fullReadMaxAge = devPollingDailyCallCap, devPollingDayAllowance, devPollingFullReadMaxAgeDays
	}
	vars := map[string]string{
		"PLANIT_BASE_URL":                     planItBaseURL,
		"POLLING_ENABLED_DEFAULT":             pollingEnabledDefault(env),
		"POLLING_DAILY_CALL_CAP":              dailyCap,
		"POLLING_HOURLY_CALL_CAP":             pollingHourlyCallCap,
		"POLLING_MIN_REQUEST_SPACING_SECONDS": "60",
		"POLLING_DELTA_SLOTS":                 "09:00,12:00,15:00,17:00",
		"POLLING_DELTA_MAX_PAGES":             "20",
		"POLLING_DAY_ALLOWANCE":               dayAllowance,
		"POLLING_FULL_READ_MAX_AGE_DAYS":      fullReadMaxAge,
		"POLLING_RUN_BUDGET_MINUTES":          "55",
		"NOTIFY_QUIET_START":                  "22:00",
		"NOTIFY_QUIET_END":                    "07:00",
		"NOTIFY_EVENT_SURGE_THRESHOLD":        "10000",
		"NOTIFY_PUSH_RECOVERY_ENABLED":        "true",
	}
	if env == "dev" {
		vars["POLLING_AREA_ID"] = devPollingAreaID
		vars["POLLING_ORACLE_ENABLED"] = "true"
	}
	return vars
}

// pollingEnabledDefault is POLLING_ENABLED_DEFAULT, which applies until the
// polling switch is first set through /v1/admin/polling. The API and the poll
// job must agree, so both read it from here.
func pollingEnabledDefault(env string) string {
	if env == "prod" {
		return "true"
	}
	return "false"
}

func pollJobEnv(env string) app.EnvironmentVarArray {
	vars := pollSettings(env)
	names := make([]string, 0, len(vars))
	for name := range vars {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make(app.EnvironmentVarArray, 0, len(names))
	for _, name := range names {
		out = append(out, app.EnvironmentVarArgs{Name: pulumi.String(name), Value: pulumi.String(vars[name])})
	}
	return out
}

// createBlobStorage provisions the per-environment Storage Account and its share-cards container
// for the public share-page OG images, and grants the API's user-assigned managed identity
// (cosmosDataIdentity) Storage Blob Data Contributor so it can cache-once baked cards. The CI
// OIDC identity also keeps Storage Blob Data Contributor on the account.
//
// Shared-key access is disabled, so all data-plane access is AAD/RBAC only: CI must use
// `--auth-mode login` for blob I/O.
func createBlobStorage(ctx *pulumi.Context, env string, resourceGroupName pulumi.StringOutput, ciServicePrincipalID string, cosmosDataIdentityPrincipalID pulumi.StringOutput, tags pulumi.StringMap) error {
	// Storage account names are 3-24 chars, lowercase alphanumeric, globally unique. "st" prefix
	// follows the resource-type naming convention; the hyphens from the usual "-town-crier-"
	// pattern are dropped because they are invalid in a storage account name.
	account, err := storage.NewStorageAccount(ctx, StorageAccountName(env), &storage.StorageAccountArgs{
		AccountName:       pulumi.String(StorageAccountName(env)),
		ResourceGroupName: resourceGroupName,
		Kind:              pulumi.String(string(storage.KindStorageV2)),
		Sku: &storage.SkuArgs{
			Name: pulumi.String(string(storage.SkuName_Standard_LRS)),
		},
		AccessTier:             storage.AccessTierHot,
		AllowBlobPublicAccess:  pulumi.Bool(false),
		AllowSharedKeyAccess:   pulumi.Bool(false),
		EnableHttpsTrafficOnly: pulumi.Bool(true),
		MinimumTlsVersion:      pulumi.String(string(storage.MinimumTlsVersion_TLS1_2)),
		NetworkRuleSet: &storage.NetworkRuleSetArgs{
			Bypass:        pulumi.String("None"),
			DefaultAction: storage.DefaultActionAllow,
		},
		Tags: tags,
		// Azure's API is inconsistent about echoing networkRuleSet.ipRules/virtualNetworkRules
		// as [] vs omitting them entirely — dev and prod disagreed in opposite directions when
		// this was declared as an explicit empty array, so ignore both sub-paths rather than
		// chase a literal value that only matches one stack.
	}, pulumi.IgnoreChanges([]string{"networkRuleSet.ipRules", "networkRuleSet.virtualNetworkRules"}))
	if err != nil {
		return err
	}

	_, err = storage.NewBlobContainer(ctx, fmt.Sprintf("share-cards-%s", env), &storage.BlobContainerArgs{
		AccountName:       account.Name,
		ResourceGroupName: resourceGroupName,
		ContainerName:     pulumi.String("share-cards"),
		PublicAccess:      storage.PublicAccessNone,
	})
	if err != nil {
		return err
	}

	// Scoped to the account (it holds only this one container). PrincipalId is the CI service
	// principal (town-crier-github-actions) object ID.
	subscriptionID := subscriptionFromID(account.ID())
	_, err = authorization.NewRoleAssignment(ctx, fmt.Sprintf("seo-snapshot-blob-contributor-%s", env), &authorization.RoleAssignmentArgs{
		Scope: account.ID(),
		RoleDefinitionId: pulumi.Sprintf(
			"/subscriptions/%s/providers/Microsoft.Authorization/roleDefinitions/%s", subscriptionID, storageBlobDataContributorRoleID),
		PrincipalId:   pulumi.String(ciServicePrincipalID),
		PrincipalType: pulumi.String(string(authorization.PrincipalTypeServicePrincipal)),
	})
	if err != nil {
		return err
	}

	// Same role for the API's managed identity, so the share-page OG handler can cache baked cards.
	_, err = authorization.NewRoleAssignment(ctx, fmt.Sprintf("share-cards-blob-contributor-%s", env), &authorization.RoleAssignmentArgs{
		Scope: account.ID(),
		RoleDefinitionId: pulumi.Sprintf(
			"/subscriptions/%s/providers/Microsoft.Authorization/roleDefinitions/%s", subscriptionID, storageBlobDataContributorRoleID),
		PrincipalId:   cosmosDataIdentityPrincipalID,
		PrincipalType: pulumi.String(string(authorization.PrincipalTypeServicePrincipal)),
	})
	if err != nil {
		return err
	}

	return nil
}

// createBackupStorage provisions the per-environment backup Storage Account (Cool tier, same
// hardening as createBlobStorage), its private pg-backups container and the retention policy.
// Only the backup identity gets a data-plane role: CI and the API identity get none.
func createBackupStorage(ctx *pulumi.Context, env string, resourceGroupName pulumi.StringOutput, backupIdentityPrincipalID pulumi.StringOutput, tags pulumi.StringMap) error {
	account, err := storage.NewStorageAccount(ctx, BackupStorageAccountName(env), &storage.StorageAccountArgs{
		AccountName:       pulumi.String(BackupStorageAccountName(env)),
		ResourceGroupName: resourceGroupName,
		Kind:              pulumi.String(string(storage.KindStorageV2)),
		Sku: &storage.SkuArgs{
			Name: pulumi.String(string(storage.SkuName_Standard_LRS)),
		},
		AccessTier:             storage.AccessTierCool,
		AllowBlobPublicAccess:  pulumi.Bool(false),
		AllowSharedKeyAccess:   pulumi.Bool(false),
		EnableHttpsTrafficOnly: pulumi.Bool(true),
		MinimumTlsVersion:      pulumi.String(string(storage.MinimumTlsVersion_TLS1_2)),
		NetworkRuleSet: &storage.NetworkRuleSetArgs{
			Bypass:        pulumi.String("None"),
			DefaultAction: storage.DefaultActionAllow,
		},
		Tags: tags,
	}, pulumi.IgnoreChanges([]string{"networkRuleSet.ipRules", "networkRuleSet.virtualNetworkRules"}))
	if err != nil {
		return err
	}

	_, err = storage.NewBlobContainer(ctx, fmt.Sprintf("pg-backups-%s", env), &storage.BlobContainerArgs{
		AccountName:       account.Name,
		ResourceGroupName: resourceGroupName,
		ContainerName:     pulumi.String(backupContainerName),
		PublicAccess:      storage.PublicAccessNone,
	})
	if err != nil {
		return err
	}

	_, err = storage.NewManagementPolicy(ctx, fmt.Sprintf("pg-backups-retention-%s", env), &storage.ManagementPolicyArgs{
		AccountName:          account.Name,
		ResourceGroupName:    resourceGroupName,
		ManagementPolicyName: pulumi.String("default"),
		Policy: &storage.ManagementPolicySchemaArgs{
			Rules: storage.ManagementPolicyRuleArray{
				&storage.ManagementPolicyRuleArgs{
					Name:    pulumi.String("delete-old-backups"),
					Enabled: pulumi.Bool(true),
					Type:    pulumi.String("Lifecycle"),
					Definition: &storage.ManagementPolicyDefinitionArgs{
						Filters: &storage.ManagementPolicyFilterArgs{
							BlobTypes: pulumi.StringArray{pulumi.String("blockBlob")},
						},
						Actions: &storage.ManagementPolicyActionArgs{
							BaseBlob: &storage.ManagementPolicyBaseBlobArgs{
								Delete: &storage.DateAfterModificationArgs{
									DaysAfterCreationGreaterThan: pulumi.Float64(backupRetentionDays),
								},
							},
						},
					},
				},
			},
		},
	})
	if err != nil {
		return err
	}

	_, err = authorization.NewRoleAssignment(ctx, fmt.Sprintf("pg-backups-blob-contributor-%s", env), &authorization.RoleAssignmentArgs{
		Scope: account.ID(),
		RoleDefinitionId: pulumi.Sprintf(
			"/subscriptions/%s/providers/Microsoft.Authorization/roleDefinitions/%s", subscriptionFromID(account.ID()), storageBlobDataContributorRoleID),
		PrincipalId:   backupIdentityPrincipalID,
		PrincipalType: pulumi.String(string(authorization.PrincipalTypeServicePrincipal)),
	})
	return err
}
