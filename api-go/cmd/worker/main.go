// Command worker runs the Town Crier background-worker modes as short-lived
// Container Apps Jobs. One process per job: WORKER_MODE selects the mode,
// the process runs it once, flushes telemetry, and exits with a status code.
package main

import (
	"context"
	"errors"
	"log"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AmyDe/town-crier/api-go/internal/acsemail"
	"github.com/AmyDe/town-crier/api-go/internal/apns"
	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/appstorereconcile"
	"github.com/AmyDe/town-crier/api-go/internal/appstoreserverapi"
	"github.com/AmyDe/town-crier/api-go/internal/authorities"
	"github.com/AmyDe/town-crier/api-go/internal/billing"
	"github.com/AmyDe/town-crier/api-go/internal/devicetokens"
	"github.com/AmyDe/town-crier/api-go/internal/digest"
	"github.com/AmyDe/town-crier/api-go/internal/dormant"
	"github.com/AmyDe/town-crier/api-go/internal/email"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/erasure"
	"github.com/AmyDe/town-crier/api-go/internal/fcm"
	"github.com/AmyDe/town-crier/api-go/internal/ledgerbackfill"
	"github.com/AmyDe/town-crier/api-go/internal/metrics"
	"github.com/AmyDe/town-crier/api-go/internal/notifications"
	"github.com/AmyDe/town-crier/api-go/internal/notificationstate"
	"github.com/AmyDe/town-crier/api-go/internal/notifydispatch"
	"github.com/AmyDe/town-crier/api-go/internal/offercodes"
	"github.com/AmyDe/town-crier/api-go/internal/pgpurge"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres"
	"github.com/AmyDe/town-crier/api-go/internal/playbilling"
	"github.com/AmyDe/town-crier/api-go/internal/polling"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/savedapplications"
	"github.com/AmyDe/town-crier/api-go/internal/sesemail"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptions"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionsweep"
	"github.com/AmyDe/town-crier/api-go/internal/watchzones"
	"github.com/AmyDe/town-crier/api-go/internal/webhooks"
	"github.com/AmyDe/town-crier/api-go/internal/worker"
	"go.opentelemetry.io/otel"
)

type stores struct {
	app          *applications.PostgresStore
	zone         *watchzones.PostgresStore
	profile      *profiles.PostgresStore
	profileAdmin *profiles.PostgresAdminStore
	notification *notifications.PostgresStore
	notifState   *notificationstate.PostgresStore
	device       *devicetokens.PostgresStore
	savedApp     *savedapplications.PostgresStore
	offerCode    *offercodes.PostgresStore
	lease        *polling.PostgresLeaseStore
	appleNotif   *subscriptions.PostgresNotificationStore
	webhook      *webhooks.PostgresStore
	ledger       *entitlements.Eraser
	// shadow is nil unless the subscription ledger runs in shadow mode.
	shadow *entitlements.Shadow
	// primary is nil unless the subscription ledger runs in primary mode.
	primary *entitlements.Service
	// grants reads the ledger in any mode, for erasure.
	grants *entitlements.Service
}

func newStores(pool *pgxpool.Pool, logger *slog.Logger) *stores {
	return &stores{
		app:          applications.NewPostgresStore(pool),
		zone:         watchzones.NewPostgresStore(pool),
		profile:      profiles.NewPostgresStore(pool),
		profileAdmin: profiles.NewPostgresAdminStore(pool),
		notification: notifications.NewPostgresStore(pool),
		notifState:   notificationstate.NewPostgresStore(pool),
		device:       devicetokens.NewPostgresStore(pool),
		savedApp:     savedapplications.NewPostgresStore(pool),
		offerCode:    offercodes.NewPostgresStore(pool, logger),
		lease:        polling.NewPostgresLeaseStore(pool, time.Now),
		appleNotif:   subscriptions.NewPostgresNotificationStore(pool, time.Now),
		webhook:      webhooks.NewPostgresStore(pool),
		ledger:       entitlements.NewEraser(pool),
		grants:       entitlements.NewService(pool, logger, time.Now),
	}
}

func main() {
	os.Exit(run())
}

// shutdownContext returns a context cancelled by SIGINT or SIGTERM, so a
// Container Apps stop ends the running mode and its deferred cleanup runs.
func shutdownContext(parent context.Context) (context.Context, context.CancelFunc) {
	return signal.NotifyContext(parent, syscall.SIGINT, syscall.SIGTERM)
}

// run is split from main so its defers run before os.Exit.
func run() int {
	ctx, stop := shutdownContext(context.Background())
	defer stop()

	cfg, err := platform.LoadConfig()
	if err != nil {
		log.Print(err)
		return 1
	}

	// The bridge targets the global LoggerProvider, which SetupTelemetry
	// replaces next; the global provider upgrades this logger in place.
	logger := platform.NewOTelLogger(os.Stdout, cfg.LogLevel)

	mode := os.Getenv("WORKER_MODE")

	shutdownTelemetry, err := platform.SetupTelemetry(context.Background(), logger)
	if err != nil {
		log.Print(err)
		return 1
	}
	// The flush uses its own context so it still runs after a stop signal.
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := shutdownTelemetry(shutdownCtx); err != nil {
			logger.Error("telemetry shutdown", "error", err)
		}
	}()

	registry := metrics.New(otel.Meter(metrics.MeterName))

	pool, perr := postgres.NewPoolFromEnv(ctx, poolOptions(mode)...)
	if perr != nil {
		logger.Error("postgres: build pool", "error", perr)
		return 1
	}
	defer pool.Close()

	if worker.IsApplicationLocationsMode(mode) {
		return worker.RunApplicationLocations(ctx, mode, buildApplicationLocations(pool, logger), logger)
	}

	st := newStores(pool, logger)
	st.shadow = buildShadow(cfg.SubscriptionLedgerMode, pool, logger)
	st.primary = buildPrimaryLedger(cfg.SubscriptionLedgerMode, pool, st, logger)

	digester := buildDigester(cfg, registry, st, logger)
	dormantRunner := buildDormant(cfg, st, logger)
	sweepRunner := buildSweep(cfg, st, logger)

	purger := buildPurger(cfg, pool, st, logger)

	// Built only for its own mode so a malformed poll setting fails only that
	// job. Declared as the interface so the unbuilt case stays a true nil.
	var poller worker.PollRunner
	if mode == "poll" {
		adapter, err := buildPoller(cfg, pool, registry, st, logger)
		if err != nil {
			logger.Error("build poller", "error", err)
			return 1
		}
		poller = adapter
	}

	// A nil Notifier is a no-op, so the other modes need none.
	var notifier *subscriptionevents.Notifier
	if mode == modeAppStoreReconcile || mode == modeStripeReconcile || mode == modePlayReconcile {
		notifier = buildNotifier(cfg, st, logger)
	}
	billingService := buildWorkerBilling(cfg, mode, st, notifier, logger)

	var reconciler worker.AppStoreReconcileRunner
	if r := buildAppStoreReconcile(cfg, st, logger, appleOptions(billingService)...); r != nil {
		reconciler = appStoreReconcileRunner{cycle: r, notifier: notifier}
	}

	var stripeReconciler worker.StripeReconcileRunner
	if mode == modeStripeReconcile && billingService != nil {
		stripeReconciler = stripeReconcileRunner{billing: billingService, notifier: notifier}
	}

	playReconciler := buildPlayReconcile(cfg, mode, st, notifier, billingService, logger)

	// Built only for its own mode so a gazetteer problem cannot affect any
	// other job.
	var seoCataloger worker.SEOCatalogRunner
	if mode == "seo-catalog" {
		seo, err := buildSEO(pool, logger)
		if err != nil {
			logger.Error("build seo runners", "error", err)
			return 1
		}
		seoCataloger = newSEOCatalogRunner(seo, platform.CurrentDeploymentEnvironment(), buildIndexNow(pool, logger))
	}

	// Built only for its own mode so missing backup config fails only that job.
	var backuper worker.BackupRunner
	if mode == "pg-backup" {
		b, err := buildBackup(os.Getenv, pool, logger)
		if err != nil {
			logger.Error("build backup", "error", err)
			return 1
		}
		backuper = b
	}

	// Runs in every ledger mode: it fills the ledger before shadow writes start.
	var backfill worker.LedgerBackfillRunner
	if mode == "subscription-ledger-backfill" {
		backfill = buildLedgerBackfill(pool, st, logger)
	}

	return worker.Run(ctx, mode, digester, dormantRunner, poller, sweepRunner, purger, reconciler, seoCataloger, backuper, logger,
		worker.WithLedgerBackfill(backfill), worker.WithStripeReconcile(stripeReconciler),
		worker.WithPlayReconcile(playReconciler))
}

func buildPurger(cfg platform.Config, pool *pgxpool.Pool, st *stores, logger *slog.Logger) *pgpurge.Handler {
	return pgpurge.New(
		st.notification,
		st.device,
		st.webhook,
		time.Duration(cfg.NotificationsRetentionDays)*24*time.Hour,
		time.Duration(cfg.DeviceRegistrationsRetentionDays)*24*time.Hour,
		time.Now,
		logger,
	).WithPollRetention(polling.NewPostgresRetentionStore(pool))
}

// buildShadow returns nil, which leaves the ledger off, unless mode is shadow.
func buildShadow(mode platform.LedgerMode, pool *pgxpool.Pool, logger *slog.Logger) *entitlements.Shadow {
	if mode != platform.LedgerModeShadow {
		return nil
	}
	return entitlements.NewShadow(entitlements.NewService(pool, logger, time.Now), logger)
}

// buildPrimaryLedger returns nil unless mode is primary.
func buildPrimaryLedger(mode platform.LedgerMode, pool *pgxpool.Pool, st *stores, logger *slog.Logger) *entitlements.Service {
	if mode != platform.LedgerModePrimary {
		return nil
	}
	seeder := ledgerbackfill.Seeder(st.offerCode, time.Now)
	return entitlements.NewService(pool, logger, time.Now, entitlements.WithSeeder(seeder))
}

func buildLedgerBackfill(pool *pgxpool.Pool, st *stores, logger *slog.Logger) *ledgerbackfill.Runner {
	var opts []ledgerbackfill.Option
	if st.primary != nil {
		opts = append(opts, ledgerbackfill.LedgerAuthoritative())
	}
	return ledgerbackfill.New(ledgerbackfill.NewPostgresCandidates(pool), st.offerCode,
		entitlements.NewService(pool, logger, time.Now), logger, time.Now, opts...)
}

// buildNotifyFanOut returns the collaborators the poll runner's event
// dispatcher needs; the caller adds WithMetrics.
func buildNotifyFanOut(cfg platform.Config, registry *metrics.Registry, pool *pgxpool.Pool, st *stores, logger *slog.Logger) (*notifydispatch.DecisionDispatcher, *notifydispatch.Enqueuer, *notifydispatch.PushCoalescer) {
	pushDispatcher := buildPlatformDispatcher(cfg, registry, logger)
	coalescer := notifydispatch.NewPushCoalescer(st.device, st.notifState, pushDispatcher, st.zone, st.notification, time.Now, logger)
	if cfg.NotifyPushRecoveryEnabled {
		coalescer = coalescer.WithRecovery(st.notification, st.profile).
			WithRecoveryReporting(pushExpiryEvents{events: polling.NewPostgresPollEventStore(pool)}, registry)
	}
	outbox := webhooks.NewOutbox(pool, authorities.NewLookup(), uuid.NewString, time.Now)
	enqueuer := notifydispatch.NewEnqueuer(
		st.notification, st.zone, st.profile, coalescer,
		uuid.NewString, time.Now, logger,
	).WithWebhooks(outbox)
	dispatcher := notifydispatch.NewDecisionDispatcher(
		st.notification, st.zone, st.savedApp, st.profile, coalescer,
		uuid.NewString, time.Now, logger,
	).WithWebhooks(outbox)
	return dispatcher, enqueuer, coalescer
}

// pushExpiryEvents adapts the poll_event store to the coalescer's expiry recorder.
type pushExpiryEvents struct {
	events *polling.PostgresPollEventStore
}

func (p pushExpiryEvents) RecordPushExpired(ctx context.Context, at time.Time, count int) error {
	return p.events.Record(ctx, polling.PollEvent{Kind: polling.EventPushExpired, At: at, Detail: count})
}

func buildDigester(cfg platform.Config, registry *metrics.Registry, st *stores, logger *slog.Logger) *digest.Handler {
	profileStore := digestProfiles{
		admin: st.profileAdmin,
		point: st.profile,
	}

	emailSender := buildInstrumentedEmailSender(cfg, logger)
	dispatcher := buildPlatformDispatcher(cfg, registry, logger)

	return digest.NewHandler(
		profileStore,
		st.notification,
		st.zone,
		st.notifState,
		st.device,
		emailSender,
		dispatcher,
		logger,
		time.Now,
	)
}

// digestProfiles combines the cross-user digest-day selector and the per-user
// read into the digest handler's single profile interface.
type digestProfiles struct {
	admin profiles.AdminProfileStore
	point profiles.Store
}

func (p digestProfiles) ByDigestDay(ctx context.Context, day time.Weekday, notSentSince time.Time) ([]*profiles.UserProfile, error) {
	return p.admin.ByDigestDay(ctx, day, notSentSince)
}

func (p digestProfiles) MarkWeeklyDigestSent(ctx context.Context, userID string, at time.Time) error {
	return p.admin.MarkWeeklyDigestSent(ctx, userID, at)
}

func (p digestProfiles) Get(ctx context.Context, userID string) (*profiles.UserProfile, error) {
	return p.point.Get(ctx, userID)
}

func buildDormant(cfg platform.Config, st *stores, logger *slog.Logger) *dormant.Handler {
	return dormant.New(st.profileAdmin, dormantDeleters(cfg, st, logger), logger, time.Now)
}

func dormantDeleters(cfg platform.Config, st *stores, logger *slog.Logger) erasure.Deleters {
	// Every deleter must be the Postgres store: the GDPR cascade must not miss a row.
	return erasure.Deleters{
		Notifications:       st.notification,
		WatchZones:          st.zone,
		SavedApplications:   st.savedApp,
		DeviceRegistrations: st.device,
		NotificationState:   erasure.NotificationStateChild(st.notifState),
		Webhooks:            st.webhook,
		OfferCodes:          st.offerCode,
		Billing: erasure.BillingErasers(
			billing.NewEraserFromConfig(cfg, st.profile),
			playbilling.NewEraserFromConfig(cfg, st.grants),
		),
		SubscriptionLedger: st.ledger,
		Profile:            st.profile,
		Auth0:              buildAuth0Deleter(cfg, logger),
		ProfileAbsent:      func(e error) bool { return errors.Is(e, profiles.ErrNotFound) },
	}
}

// buildAuth0Deleter returns a no-op when Auth0 M2M is unconfigured, so the
// stored data is still erased.
func buildAuth0Deleter(cfg platform.Config, logger *slog.Logger) erasure.Auth0Deleter {
	if !cfg.Auth0M2MConfigured() {
		logger.Info("auth0 m2m unconfigured; dormant cleanup will skip Auth0 user deletion (NoOp)")
		return profiles.NoOpAuth0Client{}
	}
	return newAuth0Client(cfg)
}

func buildSweep(cfg platform.Config, st *stores, logger *slog.Logger) sweepRunner {
	adminStore := st.profileAdmin
	notifier := buildNotifier(cfg, st, logger)
	opts := []subscriptionsweep.Option{subscriptionsweep.WithShadow(st.shadow)}
	if st.primary != nil {
		opts = append(opts, subscriptionsweep.WithLedger(st.primary))
	}
	handler := subscriptionsweep.New(adminStore, adminStore, buildAuth0Syncer(cfg, logger), notifier, logger, time.Now, opts...)
	return sweepRunner{cycle: handler, notifier: notifier}
}

// buildNotifier sends subscription events to the owner. A misconfigured
// webhook list leaves none, so the job still runs.
func buildNotifier(cfg platform.Config, st *stores, logger *slog.Logger) *subscriptionevents.Notifier {
	webhooks, err := subscriptionevents.ParseWebhooks(cfg.SubscriptionWebhooks.Expose())
	if err != nil {
		logger.Error("subscription webhooks misconfigured; running with none", "error", err)
	}
	return subscriptionevents.NewNotifier(st.profileAdmin, webhooks, subscriptionevents.NewHTTPClient(), logger, time.Now)
}

// buildAuth0Syncer returns a no-op when Auth0 M2M is unconfigured, so the stored
// tier is still reverted. The Auth0 tier metadata is informational: EffectiveTier
// already treats a lapsed user as Free.
func buildAuth0Syncer(cfg platform.Config, logger *slog.Logger) subscriptionsweep.Auth0Syncer {
	if !cfg.Auth0M2MConfigured() {
		logger.Info("auth0 m2m unconfigured; subscription sweep will skip Auth0 tier sync (NoOp)")
		return profiles.NoOpAuth0Client{}
	}
	return newAuth0Client(cfg)
}

// newAuth0Client builds the Auth0 Management (M2M) client. The static span name
// "Auth0 token" keeps cardinality low; the host lands in server.address.
func newAuth0Client(cfg platform.Config) *profiles.Auth0Client {
	auth0HTTP := platform.WrapHTTPClient(
		&http.Client{Timeout: 30 * time.Second},
		func(string, *http.Request) string { return "Auth0 token" },
	)
	return profiles.NewAuth0Client(
		auth0HTTP,
		"https://"+cfg.Auth0Domain,
		cfg.Auth0M2MClientID,
		cfg.Auth0M2MClientSecret,
	)
}

// buildAppStoreReconcile reuses the live webhook's JWSVerifier and
// NotificationProcessor so a recovered notification cannot double-apply against
// a concurrent live delivery. It returns nil, logged and not fatal, when the job
// is disabled or the key material fails to parse, so the other modes sharing
// this process cannot crash-loop.
func buildAppStoreReconcile(cfg platform.Config, st *stores, logger *slog.Logger, extra ...subscriptions.Option) *appstorereconcile.Handler {
	if !cfg.AppStoreReconcileEnabled {
		logger.Info("appstore-reconcile unconfigured (APPSTORE_RECONCILE_ENABLED unset); appstore-reconcile mode will refuse to run")
		return nil
	}

	appleRoots, err := subscriptions.LoadAppleRootCertificates()
	if err != nil {
		logger.Error("appstore-reconcile: load apple root certificates; appstore-reconcile mode will refuse to run", "error", err)
		return nil
	}
	jwsVerifier, err := subscriptions.NewJWSVerifier(appleRoots, time.Now)
	if err != nil {
		logger.Error("appstore-reconcile: build jws verifier; appstore-reconcile mode will refuse to run", "error", err)
		return nil
	}

	apiClient, err := appstoreserverapi.NewClient(appstoreserverapi.Options{
		SigningKey:  cfg.AppStoreServerAPIKey.Expose(),
		KeyID:       cfg.AppStoreServerAPIKeyID,
		IssuerID:    cfg.AppStoreServerAPIIssuerID,
		BundleID:    cfg.AppleBundleID,
		Environment: cfg.AppStoreServerAPIEnvironment,
	}, time.Now)
	if err != nil {
		logger.Error("appstore-reconcile: build app store server api client; appstore-reconcile mode will refuse to run", "error", err)
		return nil
	}

	opts := []subscriptions.Option{subscriptions.WithShadow(st.shadow)}
	if st.primary != nil {
		opts = append(opts, subscriptions.WithPrimaryLookup(st.primary, st.profile, st.profileAdmin), subscriptions.WithLedger(st.primary))
	}
	opts = append(opts, extra...)
	processor := subscriptions.NewNotificationProcessor(
		jwsVerifier,
		st.profileAdmin,
		buildAuth0Syncer(cfg, logger),
		st.appleNotif,
		cfg.AppleBundleID,
		cfg.AppleEnvironments,
		nil,
		logger,
		opts...,
	)

	lookback := time.Duration(cfg.AppStoreReconcileLookbackHours) * time.Hour
	return appstorereconcile.New(apiClient, jwsVerifier, st.appleNotif, processor, lookback, cfg.AppStoreReconcileApplyEnabled, logger, time.Now)
}

// buildInstrumentedEmailSender gives each email one "Email send" span, distinct
// from the underlying provider HTTP client spans.
func buildInstrumentedEmailSender(cfg platform.Config, logger *slog.Logger) *email.InstrumentedSender {
	return email.NewInstrumentedSender(buildEmailSender(cfg, logger))
}

type emailBuilders struct {
	acs func(cfg platform.Config, logger *slog.Logger) email.EmailSender
	ses func(opts sesemail.Options) (email.EmailSender, error)
}

func buildEmailSender(cfg platform.Config, logger *slog.Logger) email.EmailSender {
	return buildEmailSenderWith(cfg, logger, emailBuilders{
		acs: buildACSSender,
		ses: func(opts sesemail.Options) (email.EmailSender, error) { return sesemail.NewClient(opts) },
	})
}

func buildEmailSenderWith(cfg platform.Config, logger *slog.Logger, b emailBuilders) email.EmailSender {
	switch cfg.EmailProvider {
	case "", "acs":
		return b.acs(cfg, logger)
	case "ses":
		if cfg.SESSenderRoleARN == "" {
			logger.Error("ses selected but SES_SENDER_ROLE_ARN unset; emails disabled (NoOp sender)")
			return email.NewNoOpSender()
		}
		sender, err := b.ses(sesemail.Options{
			Region:                  cfg.SESRegion,
			RoleARN:                 cfg.SESSenderRoleARN,
			ConfigurationSet:        cfg.SESConfigurationSet,
			ManagedIdentityClientID: cfg.AzureClientID,
		})
		if err != nil {
			logger.Error("build ses email client; falling back to NoOp sender", "error", err)
			return email.NewNoOpSender()
		}
		return sender
	default:
		logger.Error("unknown EMAIL_PROVIDER; using acs", "provider", cfg.EmailProvider)
		return b.acs(cfg, logger)
	}
}

func buildACSSender(cfg platform.Config, logger *slog.Logger) email.EmailSender {
	conn := cfg.ACSConnectionString.Expose()
	if conn == "" {
		logger.Info("acs connection string unset; emails disabled (NoOp sender)")
		return email.NewNoOpSender()
	}
	client, err := acsemail.NewClient(conn, logger, time.Now)
	if err != nil {
		logger.Error("build acs email client; falling back to NoOp sender", "error", err)
		return email.NewNoOpSender()
	}
	return client
}

func buildPushSender(cfg platform.Config, registry *metrics.Registry, logger *slog.Logger) apns.PushSender {
	if !cfg.APNsEnabled {
		logger.Info("apns disabled; digest pushes disabled (NoOp sender)")
		return apns.NewNoOpSender()
	}
	client, err := apns.NewClient(apns.Options{
		Enabled:    cfg.APNsEnabled,
		AuthKey:    cfg.APNsAuthKey.Expose(),
		KeyID:      cfg.APNsKeyID,
		TeamID:     cfg.APNsTeamID,
		BundleID:   cfg.APNsBundleID,
		UseSandbox: cfg.APNsUseSandbox,
	}, logger, time.Now)
	if err != nil {
		logger.Error("build apns client; falling back to NoOp sender", "error", err)
		return apns.NewNoOpSender()
	}
	return client.WithMetrics(registry)
}

func buildFCMSender(cfg platform.Config, registry *metrics.Registry, logger *slog.Logger) fcm.PushSender {
	if !cfg.FCMEnabled {
		logger.Info("fcm disabled; android pushes disabled (NoOp sender)")
		return fcm.NewNoOpSender()
	}
	client, err := fcm.NewClient(fcm.Options{
		Enabled:            cfg.FCMEnabled,
		ProjectID:          cfg.FCMProjectID,
		ServiceAccountJSON: cfg.FCMServiceAccountJSON.Expose(),
	}, logger, time.Now)
	if err != nil {
		logger.Error("build fcm client; falling back to NoOp sender", "error", err)
		return fcm.NewNoOpSender()
	}
	logger.Info("fcm enabled", "projectId", cfg.FCMProjectID)
	return client.WithMetrics(registry)
}

// buildPlatformDispatcher splits a recipient's tokens by platform across the
// APNs and FCM senders and prunes tokens either reports invalid.
func buildPlatformDispatcher(cfg platform.Config, registry *metrics.Registry, logger *slog.Logger) *notifydispatch.PlatformDispatcher {
	return notifydispatch.NewPlatformDispatcher(
		buildPushSender(cfg, registry, logger),
		buildFCMSender(cfg, registry, logger),
		logger,
	)
}
