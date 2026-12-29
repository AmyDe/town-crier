// Command api serves the Town Crier HTTP API.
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

	"github.com/AmyDe/town-crier/api-go/internal/addresshides"
	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/billing"
	"github.com/AmyDe/town-crier/api-go/internal/blobstore"
	"github.com/AmyDe/town-crier/api-go/internal/designations"
	"github.com/AmyDe/town-crier/api-go/internal/devicetokens"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/geocoding"
	"github.com/AmyDe/town-crier/api-go/internal/ledgerbackfill"
	"github.com/AmyDe/town-crier/api-go/internal/metrics"
	"github.com/AmyDe/town-crier/api-go/internal/notifications"
	"github.com/AmyDe/town-crier/api-go/internal/notificationstate"
	"github.com/AmyDe/town-crier/api-go/internal/offercodes"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/platform/postgres"
	"github.com/AmyDe/town-crier/api-go/internal/polling"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/savedapplications"
	"github.com/AmyDe/town-crier/api-go/internal/seopage"
	"github.com/AmyDe/town-crier/api-go/internal/shareevents"
	"github.com/AmyDe/town-crier/api-go/internal/sharepage"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptions"
	"github.com/AmyDe/town-crier/api-go/internal/watchzones"
	"github.com/AmyDe/town-crier/api-go/internal/webhooks"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel"
)

// shareCardsContainer is the Blob container the baked share-card PNGs are cached
// in. Fixed by the infra contract (ADR 0037).
const shareCardsContainer = "share-cards"

func main() {
	cfg, err := platform.LoadConfig()
	if err != nil {
		log.Fatal(err)
	}

	// NewOTelLogger fans every record out to stdout JSON (ContainerAppConsoleLogs)
	// AND the otelslog bridge. The bridge targets the GLOBAL LoggerProvider, which
	// is the no-op provider until SetupTelemetry (called next) installs an SDK one;
	// the global provider's delegation upgrades this logger in place, so building
	// it before SetupTelemetry is correct (ADR 0027).
	logger := platform.NewOTelLogger(os.Stdout, cfg.LogLevel)

	shutdownTelemetry, err := platform.SetupTelemetry(context.Background(), logger)
	if err != nil {
		log.Fatal(err)
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := shutdownTelemetry(shutdownCtx); err != nil {
			logger.Error("telemetry shutdown", "error", err)
		}
	}()

	// Built after SetupTelemetry so it binds to the installed global MeterProvider.
	registry := metrics.New(otel.Meter(metrics.MeterName))

	// Non-fatal passwordless-connectivity probe; runs in its own goroutine and only logs.
	if os.Getenv("POSTGRES_AUTH") == "azure-managed-identity" {
		go probePostgresManagedIdentity(logger)
	}

	validator, err := auth.NewAuth0Validator(cfg.Auth0Domain, cfg.Auth0Audience, logger)
	if err != nil {
		log.Fatal(err)
	}

	// Build the shared Postgres pool unconditionally — Postgres + PostGIS is the
	// only datastore. The pool is fatal if it cannot be built: the API cannot serve
	// any store-backed route without it.
	poolOpts, oerr := apiPoolOptions(os.Getenv)
	if oerr != nil {
		log.Fatalf("postgres: pool options: %v", oerr)
	}
	pool, perr := postgres.NewPoolFromEnv(context.Background(), poolOpts...)
	if perr != nil {
		log.Fatalf("postgres: build pool: %v", perr)
	}
	defer pool.Close()

	store := profiles.NewPostgresStore(pool)
	adminStore := profiles.NewPostgresAdminStore(pool)
	deviceStore := devicetokens.NewPostgresStore(pool)
	stateStore := notificationstate.NewPostgresStore(pool)
	notifStore := notifications.NewPostgresStore(pool)
	watchZoneStore := watchzones.NewPostgresStore(pool)
	appStore := applications.NewPostgresStore(pool).WithLogger(logger).
		WithReadPath(applications.NewCachedReadPath(applications.NewPostgresReadPathStore(pool), time.Now))
	savedStore := savedapplications.NewPostgresStore(pool)
	offerStore := offercodes.NewPostgresStore(pool, logger)
	appleNotifStore := subscriptions.NewPostgresNotificationStore(pool, time.Now)
	webhookEndpoints := webhooks.NewPostgresStore(pool)

	// The share-card cache is the Azure share-cards Blob container (ADR
	// 0037), authenticated by the pinned managed identity. It is optional: when
	// SHARE_CARDS_BLOB_URL is unset the store stays a nil pointer and the og:image
	// handler regenerates on every request, so the API boots without the env var.
	// Keep it a *blobstore.Store (not the interface) so newRouter can pass a genuine
	// nil interface downstream and dodge the typed-nil trap.
	var shareCardCache *blobstore.Store
	if cfg.ShareCardsBlobURL != "" {
		shareCardCache, err = blobstore.NewStore(cfg.ShareCardsBlobURL, shareCardsContainer, cfg.AzureClientID)
		if err != nil {
			log.Fatalf("share-cards blob store: %v", err)
		}
	}

	cascade, exportReaders := gdprWiring(notifStore, watchZoneStore, savedStore, deviceStore, stateStore, offerStore, webhookEndpoints, entitlements.NewEraser(pool), pool, billing.NewEraserFromConfig(cfg, store))

	appleRoots, err := subscriptions.LoadAppleRootCertificates()
	if err != nil {
		log.Fatal(err)
	}
	jwsVerifier, err := subscriptions.NewJWSVerifier(appleRoots, time.Now)
	if err != nil {
		log.Fatal(err)
	}

	var manager profiles.Auth0Manager = profiles.NoOpAuth0Client{}
	if cfg.Auth0M2MConfigured() {
		// Wrap the transport so Auth0 token/PATCH/DELETE calls emit OTel client
		// spans (Type=HTTP in AppDependencies) named "Auth0 token"; the host lands
		// in server.address.
		auth0HTTP := platform.WrapHTTPClient(
			&http.Client{Timeout: 30 * time.Second},
			func(string, *http.Request) string { return "Auth0 token" },
		)
		manager = profiles.NewAuth0Client(
			auth0HTTP,
			"https://"+cfg.Auth0Domain,
			cfg.Auth0M2MClientID,
			cfg.Auth0M2MClientSecret,
		)
	}

	geocodeClient, err := geocoding.NewClient(cfg.PostcodesIoBaseURL, &http.Client{Timeout: 30 * time.Second})
	if err != nil {
		log.Fatalf("geocoding client: %v", err)
	}
	designationClient, err := designations.NewClient(cfg.GovUkBaseURL, &http.Client{Timeout: 30 * time.Second})
	if err != nil {
		log.Fatalf("designations client: %v", err)
	}

	subscriptionWebhooks, err := subscriptionevents.ParseWebhooks(cfg.SubscriptionWebhooks.Expose())
	if err != nil {
		logger.Error("subscription webhooks misconfigured; running with none", "error", err)
		subscriptionWebhooks = nil
	}
	subscriptionNotifier := subscriptionevents.NewNotifier(adminStore, subscriptionWebhooks, subscriptionevents.NewHTTPClient(), logger, time.Now)

	shareClicks := sharepage.NewClickCounter(sharepage.NewPostgresClickStore(pool), time.Now, logger)
	clicksCtx, stopClicks := context.WithCancel(context.Background())
	defer stopClicks()
	clicksDone := make(chan struct{})
	go func() {
		defer close(clicksDone)
		shareClicks.Run(clicksCtx)
	}()

	ledgerOpts := []routerOption{withShadow(buildShadow(cfg.SubscriptionLedgerMode, pool, logger))}
	if primary := buildPrimaryLedger(cfg.SubscriptionLedgerMode, pool, logger); primary != nil {
		web := buildBilling(cfg, primary, store, manager, subscriptionNotifier, logger)
		ledgerOpts = append(ledgerOpts, withPrimaryLedger(primary, adminStore), withBilling(web),
			withPlayBilling(buildPlayBilling(cfg, primary, store, adminStore, manager, subscriptionNotifier, web, logger)))
	}

	srv := platform.NewServer(":"+cfg.Port, newRouter(validator, cfg.CorsAllowedOrigins, store, manager, cascade, exportReaders, deviceStore, stateStore, notifStore, watchZoneStore, appStore, savedStore, geocodeClient, designationClient, offerStore, adminStore, cfg.AdminAPIKey, cfg.SiteBuildKey, jwsVerifier, appleNotifStore, cfg.AppleBundleID, cfg.AppleEnvironments, registry, shareCardCache, cfg.AnonRateLimitBurst, cfg.AnonRateLimitRefillPerMinute, pollingAdminDeps{
		Switch:   polling.NewSwitch(polling.NewPostgresPollControlStore(pool), cfg.PollingEnabledDefault),
		Calls:    polling.NewPostgresPlanItCallStore(pool),
		ReadPath: applications.NewReadPathSwitch(applications.NewPostgresReadPathStore(pool)),
	}, shareClicks, subscriptionNotifier, seopage.NewPostgresStore(pool, appStore), shareevents.NewPostgresStore(pool), webhookDeps{store: webhookEndpoints, sender: webhooks.NewClient(time.Now)}, addresshides.NewPostgresStore(pool), logger, ledgerOpts...))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("api listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("serve", "error", err)
			stop()
		}
	}()

	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("shutdown", "error", err)
	}
	if !waitBounded(shutdownCtx, subscriptionNotifier.Wait) {
		logger.Warn("shutdown deadline reached with subscription webhook deliveries in flight")
	}
	// Stop the counter only after in-flight requests finish, so its final flush holds their visits.
	stopClicks()
	<-clicksDone
	logger.Info("api stopped")
}

// waitBounded runs wait and reports whether it returned before ctx ended.
// The wait goroutine is abandoned if ctx wins, which is acceptable only
// because the process is about to exit.
func waitBounded(ctx context.Context, wait func()) bool {
	done := make(chan struct{})
	go func() {
		defer close(done)
		wait()
	}()
	select {
	case <-done:
		return true
	case <-ctx.Done():
		return false
	}
}

// probePostgresManagedIdentity opens the managed-identity Postgres pool, runs a
// single SELECT current_user, and logs who we connected as. It exists solely to
// make the "API connects passwordless" milestone provable from logs and is
// strictly non-fatal: every failure is a Warn and never affects the running API.
// The goroutine self-terminates within its own bounded timeout, so it owns its
// lifetime and leaks nothing.
func probePostgresManagedIdentity(logger *slog.Logger) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := postgres.NewPoolFromEnv(ctx)
	if err != nil {
		logger.Warn("postgres managed-identity probe: build pool", "error", err)
		return
	}
	defer pool.Close()

	var currentUser string
	if err := pool.QueryRow(ctx, "SELECT current_user").Scan(&currentUser); err != nil {
		logger.Warn("postgres managed-identity probe: query", "error", err)
		return
	}
	logger.Info("postgres managed-identity probe: connected passwordless", "currentUser", currentUser)
}

// buildShadow returns nil, which leaves the ledger off, unless mode is shadow.
func buildShadow(mode platform.LedgerMode, pool *pgxpool.Pool, logger *slog.Logger) *entitlements.Shadow {
	if mode != platform.LedgerModeShadow {
		return nil
	}
	return entitlements.NewShadow(entitlements.NewService(pool, logger, time.Now), logger)
}

// buildPrimaryLedger returns nil unless mode is primary.
func buildPrimaryLedger(mode platform.LedgerMode, pool *pgxpool.Pool, logger *slog.Logger) *entitlements.Service {
	if mode != platform.LedgerModePrimary {
		return nil
	}
	seeder := ledgerbackfill.Seeder(offercodes.NewPostgresStore(pool, logger), time.Now)
	return entitlements.NewService(pool, logger, time.Now, entitlements.WithSeeder(seeder))
}
