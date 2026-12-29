package platform

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/platform/googleauth"
)

// defaultCorsOrigin is the fallback when CORS_ALLOWED_ORIGINS is unset.
const defaultCorsOrigin = "http://localhost:5173"

// defaultPostcodesIoBaseURL and defaultGovUkBaseURL are the live UK services the
// geocode and designation clients call. The defaults are the real endpoints,
// so geocoding works without any infra wiring.
const (
	defaultPostcodesIoBaseURL = "https://api.postcodes.io/"
	defaultGovUkBaseURL       = "https://www.planning.data.gov.uk/"
)

// Config holds process configuration loaded from environment variables.
// Container Apps provides env vars; load them, validate them, fail fast at
// startup.
type Config struct {
	Port     string
	LogLevel slog.Level

	// Auth0Domain and Auth0Audience configure JWT validation. They are absent
	// on the dev Go app until infra wires them; an empty value is
	// valid and yields a deny-all validator rather than a startup failure.
	Auth0Domain   string
	Auth0Audience string

	// CorsAllowedOrigins is the set of origins the CORS middleware echoes.
	// Defaults to localhost dev origin.
	CorsAllowedOrigins []string

	// AnonRateLimitBurst and AnonRateLimitRefillPerMinute configure the per-IP
	// anonymous token-bucket rate limiter (middleware.AnonRateLimit), keyed on
	// the client IP resolved via internal/clientip: AnonRateLimitBurst is the
	// bucket capacity, AnonRateLimitRefillPerMinute the steady refill rate.
	// Loaded from ANON_RATE_LIMIT_BURST / ANON_RATE_LIMIT_REFILL_PER_MINUTE.
	// Defaults: burst 120, refill 60/minute. The burst absorbs one map
	// session's pan/zoom fan-out across several endpoints; the refill caps
	// sustained scraping-shaped load.
	AnonRateLimitBurst           int
	AnonRateLimitRefillPerMinute int

	// AzureClientID pins the user-assigned managed identity used for AAD auth
	// (azidentity) by the Postgres pool (passwordless Entra token). Empty falls
	// back to the ambient managed identity.
	AzureClientID string

	// Auth0M2MClientID / Auth0M2MClientSecret are the machine-to-machine
	// client-credentials used to sync subscription tier and delete users in the
	// Auth0 Management API. When any of these (or Auth0Domain) is absent, the
	// Auth0 client falls back to a no-op.
	Auth0M2MClientID     string
	Auth0M2MClientSecret SecretString

	// ShareCardsBlobURL is the Azure Blob account URL the baked share-card PNGs
	// are cached in (the share-cards container, ADR 0037), e.g.
	// https://sttowncrierdev.blob.core.windows.net. Loaded from
	// SHARE_CARDS_BLOB_URL (the exact name infra emits). Empty means the cache is
	// unwired — so the API boots normally and the og:image handler regenerates on demand.
	// Authentication is the pinned user-assigned managed identity (AzureClientID).
	ShareCardsBlobURL string

	// PostcodesIoBaseURL and GovUkBaseURL address the outbound geocode and
	// designation upstreams. They default to the live UK services, so the clients
	// work without any env wiring; an override points them at a stub.
	PostcodesIoBaseURL string
	GovUkBaseURL       string

	// AdminAPIKey gates the /v1/admin/* endpoints (the X-Admin-Key header).
	// Empty means the admin endpoints reject every request, so an unconfigured
	// deployment exposes no admin surface.
	AdminAPIKey string

	// SubscriptionWebhooks is the raw SUBSCRIPTION_WEBHOOKS JSON array of
	// subscription-change webhook targets. It holds receiver URLs and
	// credentials, so it is a SecretString. Empty means no webhooks.
	SubscriptionWebhooks SecretString

	// SiteBuildKey gates the SEO endpoints served to the Cloudflare Worker (the
	// X-Build-Key header). It is a dedicated, least-privilege key, distinct from
	// AdminAPIKey: the SEO endpoints read only public planning data, never user
	// PII or subscriptions. Empty means they reject every request, so an
	// unconfigured deployment exposes no SEO surface.
	SiteBuildKey string

	// AppleBundleID is the App Store bundle id a verified StoreKit transaction
	// must carry (the /v1/subscriptions/verify bundle check). It defaults to the
	// canonical uk.towncrierapp.mobile — the value the iOS app is built under and
	// App Store Connect issues transactions for.
	AppleBundleID string

	// AppleEnvironments is the allowlist of StoreKit transaction environments
	// (e.g. "Production", "Sandbox") that the subscription-verify and webhook
	// paths accept. Loaded from APPLE_ENVIRONMENT (comma-separated, whitespace-
	// tolerant). Defaults to ["Production"] — fail-safe so an unconfigured
	// production deployment never accepts a free sandbox transaction. A dev/
	// TestFlight deployment sets APPLE_ENVIRONMENT=Sandbox,Production so both
	// real-money (Production) and TestFlight (Sandbox) purchases work during the
	// testing phase. Matching is case-insensitive at use-time.
	AppleEnvironments []string

	// AppStoreReconcile* configure the WORKER_MODE=appstore-reconcile job: a periodic poll of Apple's Get Notification History
	// API that detects (and, once soaked, recovers) a missed ASSN webhook
	// delivery. AppStoreReconcileEnabled gates whether the job's App Store
	// Server API client is constructed at all; when false (or when the key
	// material is missing/malformed) cmd/worker's builder returns nil and the
	// mode logs and exits 0 rather than crash-looping an optional,
	// still-rolling-out feature. AppStoreServerAPIKey is the PEM contents of
	// the .p8 signing key (the appstore-server-api-key secret);
	// AppStoreServerAPIKeyID and AppStoreServerAPIIssuerID are the matching
	// Apple-issued identifiers. AppStoreServerAPIEnvironment selects
	// "Sandbox" or "Production" — dev talks to Sandbox, prod talks to
	// Production, driven by config, not hardcoded. There is no separate
	// bundle-id config: the client reuses AppleBundleID above.
	// AppStoreReconcileApplyEnabled gates whether a detected gap is actually
	// replayed through the NotificationProcessor; it defaults to false
	// (observe-only). AppStoreReconcileLookbackHours sizes the
	// [now-lookback, now) scan window each cycle (default 30, a few hours of
	// slack over a daily cadence).
	AppStoreReconcileEnabled       bool
	AppStoreServerAPIKey           SecretString
	AppStoreServerAPIKeyID         string
	AppStoreServerAPIIssuerID      string
	AppStoreServerAPIEnvironment   string
	AppStoreReconcileApplyEnabled  bool
	AppStoreReconcileLookbackHours int

	// APNs* configure the direct APNs HTTP/2 push client the digest worker modes
	// use to deliver instant and digest alerts.
	// APNsEnabled gates whether the real sender is constructed; when false the
	// worker wires a NoOp sender so a job without a .p8 auth key boots cleanly.
	// APNsAuthKey is the PEM contents of the .p8 auth key (the apns-auth-key
	// secret, ADR 0026); APNsKeyID and APNsTeamID default to Apple's issued
	// identifiers; APNsBundleID is sent as the apns-topic header; APNsUseSandbox
	// routes to the APNs sandbox for TestFlight/dev builds.
	APNsEnabled    bool
	APNsAuthKey    SecretString
	APNsKeyID      string
	APNsTeamID     string
	APNsBundleID   string
	APNsUseSandbox bool

	// FCM* configure the direct FCM HTTP v1 push client the worker modes use to
	// deliver instant and digest alerts to Android devices, the mirror of
	// the APNs client for iOS. FCMEnabled gates whether the real sender is
	// constructed; when false the worker wires a NoOp sender so a job without a
	// service-account key boots cleanly. FCMProjectID is the Firebase/GCP project
	// id the send URL targets (/v1/projects/{id}/messages:send). FCMServiceAccountJSON
	// is the full service-account key JSON blob (the fcm-service-account secret),
	// carrying the RSA private key, client email, and token URI the JWT-bearer OAuth
	// exchange uses — the mirror of how APNsAuthKey carries the .p8. FCM has no
	// sandbox concept (dev and prod share one Firebase project), so there is no
	// FCM_USE_SANDBOX.
	FCMEnabled            bool
	FCMProjectID          string
	FCMServiceAccountJSON SecretString

	// ACSConnectionString is the Azure Communication Services connection string
	// (endpoint=...;accesskey=...) the digest worker modes use to send email via
	// the ACS Email REST client. It carries the HMAC-SHA256 access key, so it is
	// a SecretString. Empty means the worker wires a NoOp email sender.
	ACSConnectionString SecretString

	// EmailProvider selects the digest email transport: "acs" (default) or
	// "ses". Any other value is passed through for the worker to reject.
	EmailProvider string
	// SESSenderRoleARN is the AWS role the worker assumes via web identity to
	// send through SES. Empty with EmailProvider "ses" means a NoOp sender.
	SESSenderRoleARN string
	// SESConfigurationSet is the SES configuration set applied to every send.
	SESConfigurationSet string
	// SESRegion is the SES endpoint region; defaults to eu-west-2.
	SESRegion string

	// NotificationsRetentionDays is the number of days to keep Notifications rows
	// when running the pg-purge job. Loaded from NOTIFICATIONS_RETENTION_DAYS;
	// defaults to 90.
	NotificationsRetentionDays int

	// DeviceRegistrationsRetentionDays is the number of days to keep DeviceRegistrations
	// rows when running the pg-purge job. Loaded from
	// DEVICE_REGISTRATIONS_RETENTION_DAYS; defaults to 180.
	DeviceRegistrationsRetentionDays int

	// PlanItBaseURL is PLANIT_BASE_URL and defaults to the live PlanIt service.
	PlanItBaseURL string

	// PollingDailyCallCap is POLLING_DAILY_CALL_CAP, the PlanIt requests allowed
	// per budget day (prod 240, dev 60). PollingHourlyCallCap is
	// POLLING_HOURLY_CALL_CAP, the PlanIt requests allowed in any rolling hour.
	// PollingMinRequestSpacingSeconds is the gap between requests. PollingDeltaSlots is the comma-separated HH:MM
	// Europe/London delta slots. PollingDayAllowance is the budget kept back for
	// the next day's deltas. PollingFullReadMaxAgeDays forces a full window read
	// after that many days. PollingRunBudgetMinutes bounds one hourly run.
	// PollingAreaID restricts every query to one PlanIt area (0 = all).
	PollingDailyCallCap             int
	PollingHourlyCallCap            int
	PollingMinRequestSpacingSeconds int
	PollingDeltaSlots               string
	PollingDeltaMaxPages            int
	PollingDayAllowance             int
	PollingFullReadMaxAgeDays       int
	PollingRunBudgetMinutes         int
	PollingAreaID                   int
	PollingOracleEnabled            bool
	// PollingEnabledDefault is POLLING_ENABLED_DEFAULT, whether this
	// environment polls PlanIt while no polling switch is stored (unset = off).
	PollingEnabledDefault bool

	// TaggingEnabled is TAGGING_ENABLED, default false. When it is true,
	// TaggingEndpoint (TAGGING_ENDPOINT) and TaggingDeployment
	// (TAGGING_DEPLOYMENT) are required. TaggingReasoningEffort is
	// TAGGING_REASONING_EFFORT (empty sends none), TaggingMaxRequestsPerRun is
	// TAGGING_MAX_REQUESTS_PER_RUN (default 40) and TaggingBackfillDays is
	// TAGGING_BACKFILL_DAYS (default 90).
	TaggingEnabled           bool
	TaggingEndpoint          string
	TaggingDeployment        string
	TaggingReasoningEffort   string
	TaggingMaxRequestsPerRun int
	TaggingBackfillDays      int

	// NotifyQuietStart and NotifyQuietEnd are the Europe/London HH:MM quiet
	// hours; NotifyEventSurgeThreshold is the 24h event count above which the
	// dispatcher treats pending events as a surge.
	NotifyQuietStart          string
	NotifyQuietEnd            string
	NotifyEventSurgeThreshold int
	// NotifyPushRecoveryEnabled is NOTIFY_PUSH_RECOVERY_ENABLED: whether the
	// poll run re-sends pushes that earlier runs left pending (unset = off).
	NotifyPushRecoveryEnabled bool

	// SubscriptionLedgerMode is SUBSCRIPTION_LEDGER_MODE, off when unset.
	SubscriptionLedgerMode LedgerMode

	// The Stripe* fields and WebBaseURL (STRIPE_ENABLED, STRIPE_SECRET_KEY,
	// STRIPE_WEBHOOK_SECRET, STRIPE_PRICE_PERSONAL_MONTHLY,
	// STRIPE_PRICE_PRO_MONTHLY, STRIPE_PRICE_PRO_ANNUAL,
	// STRIPE_PRICE_PRO_LIFETIME, WEB_BASE_URL) configure web billing. All are
	// required when BillingEnabled reports true and optional otherwise.
	// WebBaseURL has no trailing slash.
	StripeEnabled              bool
	StripeSecretKey            SecretString
	StripeWebhookSecret        SecretString
	StripePricePersonalMonthly string
	StripePriceProMonthly      string
	StripePriceProAnnual       string
	StripePriceProLifetime     string
	WebBaseURL                 string

	// The Play* fields (PLAY_BILLING_ENABLED, PLAY_PACKAGE_NAME,
	// PLAY_SERVICE_ACCOUNT_JSON, PLAY_RTDN_AUDIENCE, PLAY_RTDN_SERVICE_ACCOUNT,
	// PLAY_ALLOW_TEST_PURCHASES) configure Google Play billing. All but the last
	// are required when PlayBillingEnabled reports true and optional otherwise.
	PlayEnabled            bool
	PlayPackageName        string
	PlayServiceAccountJSON SecretString
	PlayRTDNAudience       string
	PlayRTDNServiceAccount string
	PlayAllowTestPurchases bool
}

// LedgerMode says how the subscription ledger takes part in writes.
type LedgerMode string

// LedgerMode values. In shadow mode the ledger is written and compared beside
// the users row, which stays authoritative; in primary mode the ledger is the
// writer.
const (
	LedgerModeOff     LedgerMode = "off"
	LedgerModeShadow  LedgerMode = "shadow"
	LedgerModePrimary LedgerMode = "primary"
)

const defaultPlanItBaseURL = "https://www.planit.org.uk/"

// defaultAPNsKeyID and defaultAPNsTeamID are the identifiers Apple issued for
// the Town Crier app's .p8 auth key. Defaulting them keeps
// the digest jobs working with only the auth-key secret wired.
const (
	defaultAPNsKeyID  = "L2J5PQASN5"
	defaultAPNsTeamID = "4574VQ7N2X"
)

// defaultAppleBundleID is the canonical App Store bundle id (uk.towncrierapp.mobile),
// matching the iOS app and the uk.towncrierapp.* product ids.
const defaultAppleBundleID = "uk.towncrierapp.mobile"

// Auth0M2MConfigured reports whether the Auth0 Management (M2M) client can be
// constructed: the domain, client id, and client secret must all be present.
// When false the API uses a no-op Auth0 client.
func (c Config) Auth0M2MConfigured() bool {
	return c.Auth0Domain != "" &&
		c.Auth0M2MClientID != "" &&
		c.Auth0M2MClientSecret.Expose() != ""
}

// BillingEnabled reports whether web billing is on: STRIPE_ENABLED is true and
// the ledger is the writer.
func (c Config) BillingEnabled() bool {
	return c.StripeEnabled && c.SubscriptionLedgerMode == LedgerModePrimary
}

func (c Config) validateBilling() error {
	if !c.BillingEnabled() {
		return nil
	}
	var missing []string
	for _, v := range []struct{ name, value string }{
		{"STRIPE_SECRET_KEY", c.StripeSecretKey.Expose()},
		{"STRIPE_WEBHOOK_SECRET", c.StripeWebhookSecret.Expose()},
		{"STRIPE_PRICE_PERSONAL_MONTHLY", c.StripePricePersonalMonthly},
		{"STRIPE_PRICE_PRO_MONTHLY", c.StripePriceProMonthly},
		{"STRIPE_PRICE_PRO_ANNUAL", c.StripePriceProAnnual},
		{"STRIPE_PRICE_PRO_LIFETIME", c.StripePriceProLifetime},
		{"WEB_BASE_URL", c.WebBaseURL},
	} {
		if v.value == "" {
			missing = append(missing, v.name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("billing is enabled but these are unset: %s", strings.Join(missing, ", "))
	}
	return nil
}

// PlayBillingEnabled reports whether Google Play billing is on:
// PLAY_BILLING_ENABLED is true and the ledger is the writer.
func (c Config) PlayBillingEnabled() bool {
	return c.PlayEnabled && c.SubscriptionLedgerMode == LedgerModePrimary
}

func (c Config) validatePlay() error {
	if !c.PlayBillingEnabled() {
		return nil
	}
	var missing []string
	for _, v := range []struct{ name, value string }{
		{"PLAY_PACKAGE_NAME", c.PlayPackageName},
		{"PLAY_SERVICE_ACCOUNT_JSON", c.PlayServiceAccountJSON.Expose()},
		{"PLAY_RTDN_AUDIENCE", c.PlayRTDNAudience},
		{"PLAY_RTDN_SERVICE_ACCOUNT", c.PlayRTDNServiceAccount},
	} {
		if v.value == "" {
			missing = append(missing, v.name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("play billing is enabled but these are unset: %s", strings.Join(missing, ", "))
	}
	// The parse error is dropped: it can quote the secret.
	if _, err := googleauth.NewProvider([]byte(c.PlayServiceAccountJSON.Expose()), "", nil, time.Now); err != nil {
		return errors.New("PLAY_SERVICE_ACCOUNT_JSON is not a usable service account")
	}
	return nil
}

// LoadConfig reads configuration from the environment, applying defaults
// where a variable is unset.
func LoadConfig() (Config, error) {
	cfg := Config{
		Port:               getenv("PORT", "8080"),
		LogLevel:           slog.LevelInfo,
		Auth0Domain:        os.Getenv("AUTH0_DOMAIN"),
		Auth0Audience:      os.Getenv("AUTH0_AUDIENCE"),
		CorsAllowedOrigins: parseOrigins(os.Getenv("CORS_ALLOWED_ORIGINS")),

		AnonRateLimitBurst:           getenvInt("ANON_RATE_LIMIT_BURST", 120),
		AnonRateLimitRefillPerMinute: getenvInt("ANON_RATE_LIMIT_REFILL_PER_MINUTE", 60),

		AzureClientID: os.Getenv("AZURE_CLIENT_ID"),

		ShareCardsBlobURL: os.Getenv("SHARE_CARDS_BLOB_URL"),

		Auth0M2MClientID:     os.Getenv("AUTH0_M2M_CLIENT_ID"),
		Auth0M2MClientSecret: NewSecret(os.Getenv("AUTH0_M2M_CLIENT_SECRET")),

		PostcodesIoBaseURL: getenv("POSTCODES_IO_BASE_URL", defaultPostcodesIoBaseURL),
		GovUkBaseURL:       getenv("GOVUK_PLANNING_DATA_BASE_URL", defaultGovUkBaseURL),

		AdminAPIKey: os.Getenv("ADMIN_API_KEY"),

		SubscriptionWebhooks: NewSecret(os.Getenv("SUBSCRIPTION_WEBHOOKS")),
		SiteBuildKey:         os.Getenv("SITE_BUILD_KEY"),

		AppleBundleID:     getenv("APPLE_BUNDLE_ID", defaultAppleBundleID),
		AppleEnvironments: parseAppleEnvironments(os.Getenv("APPLE_ENVIRONMENT")),

		AppStoreReconcileEnabled:       getenvBool("APPSTORE_RECONCILE_ENABLED"),
		AppStoreServerAPIKey:           NewSecret(os.Getenv("APPSTORE_SERVER_API_KEY")),
		AppStoreServerAPIKeyID:         os.Getenv("APPSTORE_SERVER_API_KEY_ID"),
		AppStoreServerAPIIssuerID:      os.Getenv("APPSTORE_SERVER_API_ISSUER_ID"),
		AppStoreServerAPIEnvironment:   getenv("APPSTORE_SERVER_API_ENVIRONMENT", defaultAppleEnvironment),
		AppStoreReconcileApplyEnabled:  getenvBool("APPSTORE_RECONCILE_APPLY_ENABLED"),
		AppStoreReconcileLookbackHours: getenvInt("APPSTORE_RECONCILE_LOOKBACK_HOURS", 30),

		APNsEnabled:    getenvBool("APNS_ENABLED"),
		APNsAuthKey:    NewSecret(os.Getenv("APNS_AUTH_KEY")),
		APNsKeyID:      getenv("APNS_KEY_ID", defaultAPNsKeyID),
		APNsTeamID:     getenv("APNS_TEAM_ID", defaultAPNsTeamID),
		APNsBundleID:   getenv("APNS_BUNDLE_ID", defaultAppleBundleID),
		APNsUseSandbox: getenvBool("APNS_USE_SANDBOX"),

		FCMEnabled:            getenvBool("FCM_ENABLED"),
		FCMProjectID:          os.Getenv("FCM_PROJECT_ID"),
		FCMServiceAccountJSON: NewSecret(os.Getenv("FCM_SERVICE_ACCOUNT_JSON")),

		ACSConnectionString: NewSecret(os.Getenv("ACS_CONNECTION_STRING")),

		EmailProvider:       emailProvider(os.Getenv("EMAIL_PROVIDER")),
		SESSenderRoleARN:    os.Getenv("SES_SENDER_ROLE_ARN"),
		SESConfigurationSet: os.Getenv("SES_CONFIGURATION_SET"),
		SESRegion:           getenv("SES_REGION", "eu-west-2"),

		NotificationsRetentionDays:       getenvInt("NOTIFICATIONS_RETENTION_DAYS", 90),
		DeviceRegistrationsRetentionDays: getenvInt("DEVICE_REGISTRATIONS_RETENTION_DAYS", 180),

		PlanItBaseURL: getenv("PLANIT_BASE_URL", defaultPlanItBaseURL),

		PollingDailyCallCap:             getenvInt("POLLING_DAILY_CALL_CAP", 240),
		PollingHourlyCallCap:            getenvInt("POLLING_HOURLY_CALL_CAP", 15),
		PollingMinRequestSpacingSeconds: getenvInt("POLLING_MIN_REQUEST_SPACING_SECONDS", 60),
		PollingDeltaSlots:               getenv("POLLING_DELTA_SLOTS", "09:00,12:00,15:00,17:00"),
		PollingDeltaMaxPages:            getenvInt("POLLING_DELTA_MAX_PAGES", 20),
		PollingDayAllowance:             getenvInt("POLLING_DAY_ALLOWANCE", 60),
		PollingFullReadMaxAgeDays:       getenvInt("POLLING_FULL_READ_MAX_AGE_DAYS", 7),
		PollingRunBudgetMinutes:         getenvInt("POLLING_RUN_BUDGET_MINUTES", 55),
		PollingOracleEnabled:            getenvBool("POLLING_ORACLE_ENABLED"),
		PollingEnabledDefault:           getenvBool("POLLING_ENABLED_DEFAULT"),

		TaggingEnabled:           getenvBool("TAGGING_ENABLED"),
		TaggingEndpoint:          strings.TrimSpace(os.Getenv("TAGGING_ENDPOINT")),
		TaggingDeployment:        strings.TrimSpace(os.Getenv("TAGGING_DEPLOYMENT")),
		TaggingReasoningEffort:   strings.TrimSpace(os.Getenv("TAGGING_REASONING_EFFORT")),
		TaggingMaxRequestsPerRun: getenvInt("TAGGING_MAX_REQUESTS_PER_RUN", 40),
		TaggingBackfillDays:      getenvInt("TAGGING_BACKFILL_DAYS", 90),

		NotifyQuietStart:          getenv("NOTIFY_QUIET_START", "22:00"),
		NotifyQuietEnd:            getenv("NOTIFY_QUIET_END", "07:00"),
		NotifyEventSurgeThreshold: getenvInt("NOTIFY_EVENT_SURGE_THRESHOLD", 10000),
		NotifyPushRecoveryEnabled: getenvBool("NOTIFY_PUSH_RECOVERY_ENABLED"),

		StripeEnabled:              getenvBool("STRIPE_ENABLED"),
		StripeSecretKey:            NewSecret(strings.TrimSpace(os.Getenv("STRIPE_SECRET_KEY"))),
		StripeWebhookSecret:        NewSecret(strings.TrimSpace(os.Getenv("STRIPE_WEBHOOK_SECRET"))),
		StripePricePersonalMonthly: strings.TrimSpace(os.Getenv("STRIPE_PRICE_PERSONAL_MONTHLY")),
		StripePriceProMonthly:      strings.TrimSpace(os.Getenv("STRIPE_PRICE_PRO_MONTHLY")),
		StripePriceProAnnual:       strings.TrimSpace(os.Getenv("STRIPE_PRICE_PRO_ANNUAL")),
		StripePriceProLifetime:     strings.TrimSpace(os.Getenv("STRIPE_PRICE_PRO_LIFETIME")),
		WebBaseURL:                 strings.TrimRight(strings.TrimSpace(os.Getenv("WEB_BASE_URL")), "/"),

		PlayEnabled:            getenvBool("PLAY_BILLING_ENABLED"),
		PlayPackageName:        strings.TrimSpace(os.Getenv("PLAY_PACKAGE_NAME")),
		PlayServiceAccountJSON: NewSecret(strings.TrimSpace(os.Getenv("PLAY_SERVICE_ACCOUNT_JSON"))),
		PlayRTDNAudience:       strings.TrimSpace(os.Getenv("PLAY_RTDN_AUDIENCE")),
		PlayRTDNServiceAccount: strings.TrimSpace(os.Getenv("PLAY_RTDN_SERVICE_ACCOUNT")),
		PlayAllowTestPurchases: getenvBool("PLAY_ALLOW_TEST_PURCHASES"),
	}

	if raw := strings.TrimSpace(os.Getenv("POLLING_AREA_ID")); raw != "" {
		areaID, err := strconv.Atoi(raw)
		if err != nil || areaID < 0 {
			return Config{}, fmt.Errorf("parse POLLING_AREA_ID %q: want a non-negative integer", raw)
		}
		cfg.PollingAreaID = areaID
	}

	ledgerMode, err := parseLedgerMode(os.Getenv("SUBSCRIPTION_LEDGER_MODE"))
	if err != nil {
		return Config{}, err
	}
	cfg.SubscriptionLedgerMode = ledgerMode
	if err := cfg.validateBilling(); err != nil {
		return Config{}, err
	}
	if err := cfg.validatePlay(); err != nil {
		return Config{}, err
	}

	if cfg.TaggingEnabled {
		if cfg.TaggingEndpoint == "" {
			return Config{}, errors.New("TAGGING_ENDPOINT is required when TAGGING_ENABLED is true")
		}
		if cfg.TaggingDeployment == "" {
			return Config{}, errors.New("TAGGING_DEPLOYMENT is required when TAGGING_ENABLED is true")
		}
	}

	if raw := os.Getenv("LOG_LEVEL"); raw != "" {
		var level slog.Level
		if err := level.UnmarshalText([]byte(raw)); err != nil {
			return Config{}, fmt.Errorf("parse LOG_LEVEL %q: %w", raw, err)
		}
		cfg.LogLevel = level
	}

	return cfg, nil
}

func parseLedgerMode(raw string) (LedgerMode, error) {
	switch mode := strings.ToLower(strings.TrimSpace(raw)); mode {
	case "", string(LedgerModeOff):
		return LedgerModeOff, nil
	case string(LedgerModeShadow):
		return LedgerModeShadow, nil
	case string(LedgerModePrimary):
		return LedgerModePrimary, nil
	default:
		return "", fmt.Errorf("parse SUBSCRIPTION_LEDGER_MODE %q: want off, shadow or primary", raw)
	}
}

// parseOrigins splits a comma-separated origins list, trims whitespace, and
// drops empty entries. An empty or all-empty input falls back to the dev
// default when no origins are configured.
func parseOrigins(raw string) []string {
	origins := make([]string, 0, 1)
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	if len(origins) == 0 {
		return []string{defaultCorsOrigin}
	}
	return origins
}

// defaultAppleEnvironment is the production environment value. A deployment
// that does not configure APPLE_ENVIRONMENT rejects sandbox transactions,
// which is the safe default for production.
const defaultAppleEnvironment = "Production"

// parseAppleEnvironments splits a comma-separated list of Apple StoreKit
// environment names, trims whitespace, and drops empty entries. An empty or
// all-empty input returns [defaultAppleEnvironment], so an unconfigured
// production deployment rejects sandbox transactions by default.
// Values are stored as-is; callers compare case-insensitively.
func parseAppleEnvironments(raw string) []string {
	envs := make([]string, 0, 1)
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			envs = append(envs, trimmed)
		}
	}
	if len(envs) == 0 {
		return []string{defaultAppleEnvironment}
	}
	return envs
}

func emailProvider(raw string) string {
	if v := strings.ToLower(strings.TrimSpace(raw)); v != "" {
		return v
	}
	return "acs"
}

func getenv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

// getenvBool reports whether the named env var holds a truthy value. An unset,
// empty, or unparseable value is false, so a misconfigured flag fails safe
// (e.g. APNS_ENABLED defaults to off).
func getenvBool(key string) bool {
	v, err := strconv.ParseBool(strings.TrimSpace(os.Getenv(key)))
	if err != nil {
		return false
	}
	return v
}

// getenvInt returns the named env var parsed as an int, or fallback when unset,
// empty, or unparseable — so a misconfigured value fails safe to the default.
func getenvInt(key string, fallback int) int {
	v, err := strconv.Atoi(strings.TrimSpace(os.Getenv(key)))
	if err != nil {
		return fallback
	}
	return v
}
