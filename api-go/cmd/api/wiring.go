package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/AmyDe/town-crier/api-go/internal/aasa"
	"github.com/AmyDe/town-crier/api-go/internal/addresshides"
	"github.com/AmyDe/town-crier/api-go/internal/admin"
	"github.com/AmyDe/town-crier/api-go/internal/api"
	"github.com/AmyDe/town-crier/api-go/internal/applications"
	"github.com/AmyDe/town-crier/api-go/internal/assetlinks"
	"github.com/AmyDe/town-crier/api-go/internal/auth"
	"github.com/AmyDe/town-crier/api-go/internal/authorities"
	"github.com/AmyDe/town-crier/api-go/internal/billing"
	"github.com/AmyDe/town-crier/api-go/internal/blobstore"
	"github.com/AmyDe/town-crier/api-go/internal/designations"
	"github.com/AmyDe/town-crier/api-go/internal/devicetokens"
	"github.com/AmyDe/town-crier/api-go/internal/entitlements"
	"github.com/AmyDe/town-crier/api-go/internal/erasure"
	"github.com/AmyDe/town-crier/api-go/internal/geocoding"
	"github.com/AmyDe/town-crier/api-go/internal/health"
	"github.com/AmyDe/town-crier/api-go/internal/legal"
	"github.com/AmyDe/town-crier/api-go/internal/metrics"
	"github.com/AmyDe/town-crier/api-go/internal/middleware"
	"github.com/AmyDe/town-crier/api-go/internal/notifications"
	"github.com/AmyDe/town-crier/api-go/internal/notificationstate"
	"github.com/AmyDe/town-crier/api-go/internal/offercodes"
	"github.com/AmyDe/town-crier/api-go/internal/platform"
	"github.com/AmyDe/town-crier/api-go/internal/playbilling"
	"github.com/AmyDe/town-crier/api-go/internal/polling"
	"github.com/AmyDe/town-crier/api-go/internal/profiles"
	"github.com/AmyDe/town-crier/api-go/internal/savedapplications"
	"github.com/AmyDe/town-crier/api-go/internal/seopage"
	"github.com/AmyDe/town-crier/api-go/internal/shareevents"
	"github.com/AmyDe/town-crier/api-go/internal/sharepage"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptionevents"
	"github.com/AmyDe/town-crier/api-go/internal/subscriptions"
	"github.com/AmyDe/town-crier/api-go/internal/tagging"
	"github.com/AmyDe/town-crier/api-go/internal/versionconfig"
	"github.com/AmyDe/town-crier/api-go/internal/watchzones"
	"github.com/AmyDe/town-crier/api-go/internal/webhooks"
	"github.com/google/uuid"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
)

// anonymousPatterns lists the mux patterns that are served without a token.
// Every other matched route — and every unmatched request — requires a valid
// Auth0 bearer token via the fallback-deny policy.
// Keep this in lockstep with the routes wired below.
var anonymousPatterns = map[string]struct{}{
	"GET /health":                  {},
	"GET /v1/health":               {},
	"GET /v1/version-config":       {},
	"GET /v1/legal/{documentType}": {},
	"GET /v1/work-tags":            {},
	// The live SEO pages and sitemap are anonymous to Auth0; the dedicated
	// X-Build-Key gate inside the handler is their authentication (ADR 0050).
	"GET /planning":           {},
	"GET /planning/{path...}": {},
	"GET /sitemap.xml":        {},
	// Crawler policy for the API and share hosts (keeps generic crawlers off /og/).
	"GET /robots.txt": {},
	// Admin routes are anonymous to Auth0 (no bearer token); they are
	// authenticated solely by the X-Admin-Key gate inside the handlers.
	"PUT /v1/admin/subscriptions":                      {},
	"GET /v1/admin/users":                              {},
	"GET /v1/admin/stats":                              {},
	"PUT /v1/admin/users/stats-exclusion":              {},
	"GET /v1/admin/stats/excluded-domains":             {},
	"PUT /v1/admin/stats/excluded-domains":             {},
	"DELETE /v1/admin/stats/excluded-domains/{domain}": {},
	"POST /v1/admin/offer-codes":                       {},
	"GET /v1/admin/offer-codes":                        {},
	"GET /v1/admin/polling":                            {},
	"PUT /v1/admin/polling":                            {},
	"GET /v1/admin/read-path":                          {},
	"PUT /v1/admin/read-path":                          {},
	"POST /v1/admin/users/erase":                       {},

	"GET /v1/admin/address-hides/preview": {},
	"POST /v1/admin/address-hides":        {},
	"GET /v1/admin/address-hides":         {},
	"DELETE /v1/admin/address-hides/{id}": {},

	// The App Store Server Notifications webhook is Apple -> API, not user-facing,
	// so it is anonymous to Auth0; the signed JWS is its authentication. (The
	// sibling POST /v1/subscriptions/verify is authed and absent here.)
	"POST /v1/webhooks/appstore": {},
	// Stripe -> API; the Stripe-Signature header is its authentication.
	"POST /v1/webhooks/stripe": {},
	// Pub/Sub -> API; Google's OIDC bearer token is its authentication.
	"POST /v1/webhooks/googleplay": {},
	// The public applications-near-a-point endpoint is anonymous
	// to Auth0: it backs the iOS anonymous browse map, letting a fresh install
	// see real applications near a point before creating an account. It is
	// metered solely by the per-IP AnonRateLimit plus its own
	// radius/limit clamps (a point+radius read is a far more attractive
	// whole-table scraping target than the text search below).
	"GET /v1/applications/near-point": {},
	// The anonymous clusters endpoint is anonymous to Auth0: it
	// backs the iOS anonymous browse map with the same PostGIS grid-aggregated
	// clusters the authed watch-zone map renders (applications.FindClustersInZone),
	// so a fresh install sees the fully clustered set across its
	// radius circle instead of a client-side cluster over the near-point route's
	// truncated 200-row page. Grid aggregates are LESS granular than near-point's
	// raw rows, so this is no new scraping surface; it is metered solely by the
	// per-IP AnonRateLimit plus its own radius clamp, identical
	// to near-point's.
	"GET /v1/applications/clusters": {},
	// The by-slug application read is anonymous (public planning data only, no
	// user/subscriber data, no refresh-on-tap): it resolves an authority slug to
	// its area id and point-reads the application, feeding the public share page
	// and iOS inbound deep-link resolution. The sibling by-id read stays
	// authed (absent from this map).
	"GET /v1/applications/by-slug/{authoritySlug}/{ref...}": {},
	// The public share page is anonymous (public planning data only; no user data,
	// no cookies, no client-IP logging): a server-rendered HTML page for a single
	// application, the tracer surface of the shareable-page epic.
	"GET /a/{authoritySlug}/{ref...}": {},
	// The fixed App Store redirect behind the share page's "Get the app" links
	// is anonymous: it takes no destination and records only a validated share code.
	"GET /go/app-store": {},
	// Anonymous share totals: daily counts by destination, with no code,
	// application or user on the request. Metered by the per-IP AnonRateLimit.
	"POST /v1/share-events": {},
	// The public og:image card is anonymous (public planning data only; no user
	// data/cookies/IP-logging): a baked OSM map of the site served as the share
	// page's unfurl image. The ".png" suffix is enforced in the
	// handler, so the registered pattern is suffix-free.
	"GET /og/{authoritySlug}/{ref...}": {},
	// The Apple App Site Association document is anonymous: Apple's daemon fetches
	// it without a bearer token to associate the share host with the iOS app for
	// Universal Links. Content-Type is application/json and the path
	// carries no ".json" extension.
	"GET /.well-known/apple-app-site-association": {},
	// The Android Digital Asset Links document is anonymous: Android's package
	// manager fetches it without a bearer token to verify the app's autoVerify
	// intent filter for App Links, mirroring the AASA entry above.
	"GET /.well-known/assetlinks.json": {},
}

// dispatchMux satisfies auth.RequireAuth's routeMatcher: pattern matching comes
// from the embedded mux, while dispatch runs the post-auth pipeline (rate limit
// -> activity recording -> handlers).
type dispatchMux struct {
	*http.ServeMux
	dispatch http.Handler
}

func (d *dispatchMux) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	d.dispatch.ServeHTTP(w, r)
}

type notifStoreReader interface {
	GetLatestUnreadByApplications(ctx context.Context, userID string, applicationUIDs []string) (map[string]notifications.LatestUnread, error)
	CountsByUsers(ctx context.Context, userIDs []string) (map[string]notifications.NotificationCounts, error)
	Totals(ctx context.Context, excludeUserIDs []string) (notifications.NotificationTotals, error)
}

type savedStoreReader interface {
	savedapplications.Store
	CountsByUsers(ctx context.Context, userIDs []string) (map[string]int, error)
	Count(ctx context.Context, excludeUserIDs []string) (int, error)
}

type deviceStoreReader interface {
	devicetokens.Store
	CountsByUsers(ctx context.Context, userIDs []string) (map[string]int, error)
	Count(ctx context.Context, excludeUserIDs []string) (int, error)
}

type offerStoreReader interface {
	offercodes.Store
	RedeemedByUsers(ctx context.Context, userIDs []string) (map[string][]offercodes.RedeemedOfferCode, error)
	List(ctx context.Context, labelFilter *string, limit int) ([]offercodes.ListedOfferCode, error)
}

// pollingAdminDeps wires GET and PUT /v1/admin/polling and GET and PUT
// /v1/admin/read-path; a zero value leaves them unregistered.
type pollingAdminDeps struct {
	Switch   *polling.Switch
	Calls    *polling.PostgresPlanItCallStore
	ReadPath *applications.ReadPathSwitch
}

// webhookStore is the endpoint store behind the /v1/me/webhook routes.
// *webhooks.PostgresStore satisfies it.
type webhookStore interface {
	ByUserID(ctx context.Context, userID string) (webhooks.Endpoint, error)
	Create(ctx context.Context, e webhooks.Endpoint) error
	Replace(ctx context.Context, userID, rawURL string, format webhooks.Format, now time.Time) (webhooks.Endpoint, error)
	RotateSecret(ctx context.Context, userID, secret string, now time.Time) error
	ClaimTest(ctx context.Context, userID string, now time.Time) (bool, error)
	DeleteAllByUserID(ctx context.Context, userID string) error
}

// webhookSender sends the test event. *webhooks.Client satisfies it.
type webhookSender interface {
	Send(ctx context.Context, msg webhooks.Message) webhooks.Result
}

// webhookDeps wires the /v1/me/webhook routes; a zero value leaves them
// unregistered.
type webhookDeps struct {
	store  webhookStore
	sender webhookSender
}

// addressHideStore holds the addresses left off the public web pages.
// *addresshides.PostgresStore satisfies it.
type addressHideStore interface {
	Preview(ctx context.Context, authorityCode, address string) ([]addresshides.Match, error)
	Add(ctx context.Context, authorityCode, address, note string) (addresshides.Hide, bool, error)
	PreviewPostcode(ctx context.Context, postcodeKey, numberKey string) ([]addresshides.Match, error)
	AddPostcode(ctx context.Context, postcodeKey, numberKey, note string) (addresshides.Hide, bool, error)
	List(ctx context.Context) ([]addresshides.Hide, error)
	Remove(ctx context.Context, id int64) (bool, error)
	Hidden(ctx context.Context, authorityCode, address, postcode string) (bool, error)
}

type adminUserStore interface {
	profiles.AdminProfileStore
	PaidCandidates(ctx context.Context) ([]*profiles.UserProfile, error)
	UserStats(ctx context.Context, now time.Time) (profiles.UserStats, error)
	ExcludedUserIDs(ctx context.Context) ([]string, error)
	ExcludedAmong(ctx context.Context, userIDs []string) (map[string]bool, error)
	SetExcludeFromStats(ctx context.Context, userID string, excluded bool) (*string, error)
	AddExcludedDomain(ctx context.Context, domain string) error
	RemoveExcludedDomain(ctx context.Context, domain string) error
	ListExcludedDomains(ctx context.Context) ([]profiles.ExcludedDomain, error)
	StripeGrants(ctx context.Context, userIDs []string) (map[string][]entitlements.Grant, error)
}

// routerOption configures optional collaborators of newRouter.
type routerOption func(*routerOptions)

type routerOptions struct {
	shadow  *entitlements.Shadow
	primary primaryLedger
	tokens  accountTokenReader
	billing *billing.Service
	play    *playbilling.Service
}

// primaryLedger is what primary ledger mode needs from *entitlements.Service.
type primaryLedger interface {
	Write(ctx context.Context, userID string, build entitlements.Builder) (entitlements.WriteResult, error)
	Record(ctx context.Context, e entitlements.Event) (entitlements.Outcome, error)
	Owner(ctx context.Context, externalID string, sources ...entitlements.Source) (string, error)
	profiles.SubscriptionReader
}

type accountTokenReader interface {
	GetByAppAccountToken(ctx context.Context, token string) (*profiles.UserProfile, error)
}

// withPrimaryLedger makes the ledger the only subscription writer and the
// source of /v1/me's subscription fields. tokens finds a first-time Apple
// buyer.
func withPrimaryLedger(l primaryLedger, tokens accountTokenReader) routerOption {
	return func(o *routerOptions) { o.primary, o.tokens = l, tokens }
}

// withBilling serves the Stripe routes. Without it, or with a nil Service, they
// answer as billing off.
func withBilling(s *billing.Service) routerOption {
	return func(o *routerOptions) { o.billing = s }
}

// withPlayBilling serves Google Play verification and notifications. Without
// it, or with a nil Service, they answer as billing off.
func withPlayBilling(s *playbilling.Service) routerOption {
	return func(o *routerOptions) { o.play = s }
}

// withShadow mirrors every subscription writer into the ledger.
func withShadow(s *entitlements.Shadow) routerOption {
	return func(o *routerOptions) { o.shadow = s }
}

// newRouter wires the feature routes onto a mux and wraps it in the production
// middleware chain. Ordering, from outermost to innermost:
//
//		CORS -> SecurityHeaders -> ErrorBody -> Recover -> RequireAuth -> AnonRateLimit -> RateLimit -> RecordActivity -> mux
//
//	  - CORS runs first so its headers are present on every response, including
//	    the 401s and 500s produced further in.
//	  - SecurityHeaders sits just inside CORS so X-Content-Type-Options: nosniff
//	    is set on every response, including the error-body envelopes and
//	    panic-recovery 500s produced further in.
//	  - ErrorBody backfills the PascalCase envelope onto any bodyless >= 400.
//	  - Recover converts a handler panic into a 500 + Detail, which ErrorBody
//	    then renders.
//	  - RequireAuth applies the Auth0 bearer + fallback-deny policy, then
//	    dispatches through AnonRateLimit, rate limiting and activity recording.
//	  - AnonRateLimit is a no-op for authenticated requests (it
//	    only meters when auth.Subject is empty) and, unlike RateLimit/
//	    RecordActivity below, it always wraps dispatch regardless of whether the
//	    profile store is wired — a store-less boot must not leave anonymous
//	    routes completely unmetered. GET /health and GET /v1/health are exempt
//	    (ACA probes; see middleware.AnonRateLimit's doc for the convention), as
//	    is any request bearing a valid X-Build-Key: the build-key SEO endpoints authenticate inside the handler
//	    rather than via Auth0, so without this exemption the Worker's requests
//	    would be metered as anonymous.
//	  - RateLimit/RecordActivity are no-ops for anonymous routes (no subject),
//	    the mirror image of AnonRateLimit's no-op for authenticated ones.
//
// The store parameters are consumer-side interfaces backed by the Postgres
// stores. Each retains the nil-means-unwired convention so a store-less local
// boot (no datastore) leaves the corresponding routes unwired — requests fall to
// the 401 fallback — and the profile-backed rate-limit/activity middlewares are
// skipped entirely.
func newRouter(
	validator auth.TokenValidator,
	corsOrigins []string,
	store profiles.Store,
	auth0 profiles.Auth0Manager,
	cascade profiles.CascadeDeleters,
	exportReaders profiles.ExportReaders,
	deviceStore deviceStoreReader,
	stateStore notificationstate.Store,
	notifStore notifStoreReader,
	watchZoneStore watchzones.Store,
	appStore applications.Store,
	savedStore savedStoreReader,
	geocodeClient *geocoding.Client,
	designationClient *designations.Client,
	offerStore offerStoreReader,
	adminStore adminUserStore,
	adminKey string,
	siteBuildKey string,
	jwsVerifier *subscriptions.JWSVerifier,
	appleNotifStore subscriptions.Store,
	appleBundleID string,
	appleEnvironments []string,
	registry *metrics.Registry,
	shareCardCache *blobstore.Store,
	anonRateLimitBurst int,
	anonRateLimitRefillPerMinute int,
	pollingAdmin pollingAdminDeps,
	shareClicks *sharepage.ClickCounter,
	notifier *subscriptionevents.Notifier,
	seoStore seopage.Store,
	shareEventStore shareevents.Store,
	hooks webhookDeps,
	hides addressHideStore,
	logger *slog.Logger,
	opts ...routerOption,
) http.Handler {
	var ledger routerOptions
	for _, opt := range opts {
		opt(&ledger)
	}
	mux := http.NewServeMux()
	health.Routes(mux, logger)
	versionconfig.Routes(mux, logger)
	legal.Routes(mux, logger)
	tagging.Routes(mux, logger)
	authorities.Routes(mux, logger)
	api.Routes(mux, logger)
	aasa.Routes(mux, platform.AppleUniversalLinkAppID(), logger)
	assetlinks.Routes(mux, assetlinks.DefaultPackages(), logger)
	geocoding.Routes(mux, geocodeClient, logger)
	designations.Routes(mux, designationClient, logger)
	billing.Routes(mux, ledger.billing, logger, billing.WithPlayAvailable(ledger.play != nil))
	playbilling.Routes(mux, ledger.play, logger)

	var dispatch http.Handler = mux
	if store != nil {
		var meOpts []profiles.Option
		if ledger.primary != nil {
			meOpts = append(meOpts, profiles.WithSubscriptionReader(ledger.primary))
		}
		profiles.Routes(mux, store, auth0, cascade, exportReaders, time.Now, logger, meOpts...)
		dispatch = middleware.RateLimit(middleware.NewRateLimitStore(), profiles.NewTierLookup(store, time.Now), logger)(
			middleware.RecordActivity(profiles.NewActivityRecorder(store), time.Now, logger)(mux),
		)
	}
	anonRefillPerSecond := float64(anonRateLimitRefillPerMinute) / 60
	buildKeyExempt := func(r *http.Request) bool { return applications.BuildKeyMatches(r, siteBuildKey) }
	dispatch = middleware.AnonRateLimit(middleware.NewAnonRateLimitStore(anonRefillPerSecond), anonRateLimitBurst, buildKeyExempt, logger)(dispatch)
	if store != nil && hooks.store != nil {
		webhooks.Routes(mux, hooks.store, store, hooks.sender, uuid.NewString, time.Now, logger)
	}
	if deviceStore != nil {
		devicetokens.Routes(mux, deviceStore, time.Now, logger)
	}
	if stateStore != nil {
		notificationstate.Routes(mux, stateStore, time.Now, logger)
	}
	if watchZoneStore != nil {
		// Only pass the profile options when store != nil: a typed-nil
		// *profiles.PostgresStore would defeat the handler's nil check.
		zoneOpts := []watchzones.Option{watchzones.WithMetricsRecorder(registry)}
		if store != nil {
			zoneOpts = append(zoneOpts, watchzones.WithProfileCAS(store))
			zoneOpts = append(zoneOpts, watchzones.WithProfileReader(store))
		}
		watchzones.Routes(mux, watchZoneStore, logger, zoneOpts...)
	}
	sharepage.RobotsRoutes(mux)
	if appStore != nil {
		// Pass a genuine nil interface, not a typed-nil pointer, when saving isn't
		// wired, so the handler's nil check disables refresh-on-tap.
		if savedStore != nil {
			applications.Routes(mux, appStore, savedapplications.NewSnapshotRefresher(savedStore, time.Now), authorities.NewLookup(), hides, logger)
		} else {
			applications.Routes(mux, appStore, nil, authorities.NewLookup(), hides, logger)
		}
		applications.NearPointRoutes(mux, appStore, authorities.NewLookup(), logger)
		applications.ClustersRoutes(mux, appStore, authorities.NewLookup(), logger)
	}
	// The share page and card are never served without the hide check.
	if appStore != nil && hides != nil {
		// A nil shareClicks must reach Routes as a nil interface, not a typed nil.
		if shareClicks != nil {
			sharepage.Routes(mux, appStore, authorities.NewLookup(), hides, shareClicks, logger)
		} else {
			sharepage.Routes(mux, appStore, authorities.NewLookup(), hides, nil, logger)
		}
		// shareCardCache is nil when SHARE_CARDS_BLOB_URL is unset; pass a genuine nil
		// interface so the handler's cache==nil check disables caching.
		if shareCardCache != nil {
			sharepage.ImageRoutes(mux, appStore, authorities.NewLookup(), hides, sharepage.NewOSMTileClient(), shareCardCache, logger)
		} else {
			sharepage.ImageRoutes(mux, appStore, authorities.NewLookup(), hides, sharepage.NewOSMTileClient(), nil, logger)
		}
	}
	if shareEventStore != nil {
		shareevents.Routes(mux, shareEventStore, time.Now, logger)
	}
	if seoStore != nil {
		// Anonymous to Auth0 and gated by the site build key inside the handler.
		seopage.Routes(mux, seoStore, siteBuildKey, time.Now, logger)
	}
	if store != nil && watchZoneStore != nil && appStore != nil && notifStore != nil {
		// This is the only zone-create path, and WithProfileCAS enforces the tier's
		// zone quota atomically, so concurrent creates can never exceed the limit.
		watchzones.NearbyRoutes(mux, watchZoneStore, store, appStore, notifStore, uuid.NewString, time.Now, logger, watchzones.WithMetricsRecorder(registry), watchzones.WithProfileCAS(store))
	}
	if savedStore != nil && appStore != nil {
		savedapplications.Routes(mux, savedStore, appStore, time.Now, logger)
	}
	if store != nil && offerStore != nil {
		opts := []offercodes.Option{offercodes.WithShadow(ledger.shadow)}
		if ledger.primary != nil {
			opts = append(opts, offercodes.WithLedger(ledger.primary))
		}
		offercodes.Routes(mux, offerStore, store, auth0, notifier, time.Now, logger, opts...)
	}
	if adminStore != nil && offerStore != nil {
		// Anonymous to Auth0 and gated by the X-Admin-Key. The notif/saved/device
		// readers may be nil; the handlers treat a nil reader as "metric absent".
		opts := []admin.Option{admin.WithShadow(ledger.shadow)}
		if ledger.primary != nil {
			opts = append(opts, admin.WithLedger(ledger.primary))
		}
		admin.Routes(mux, adminKey, adminStore, notifStore, savedStore, deviceStore, offerStore, auth0, notifier, offerStore, offercodes.NewRandomGenerator(), time.Now, logger, opts...)
	}
	if store != nil && adminStore != nil {
		admin.ErasureRoutes(mux, adminKey, adminStore, erasure.Deleters{
			Notifications:       cascade.Notifications,
			WatchZones:          cascade.WatchZones,
			SavedApplications:   cascade.SavedApplications,
			DeviceRegistrations: cascade.DeviceRegistrations,
			NotificationState:   cascade.NotificationState,
			Webhooks:            cascade.Webhooks,
			OfferCodes:          cascade.OfferCodes,
			Billing:             cascade.Billing,
			SubscriptionLedger:  cascade.SubscriptionLedger,
			Profile:             store,
			Auth0:               auth0,
			ProfileAbsent:       func(e error) bool { return errors.Is(e, profiles.ErrNotFound) },
		}, logger)
	}
	if hides != nil {
		admin.AddressHideRoutes(mux, adminKey, hides, authorities.NewLookup(), logger)
	}
	if pollingAdmin.Switch != nil && pollingAdmin.Calls != nil {
		admin.PollingRoutes(mux, adminKey, pollingAdmin.Switch, pollingAdmin.Calls, time.Now, logger)
	}
	if pollingAdmin.ReadPath != nil {
		admin.ReadPathRoutes(mux, adminKey, pollingAdmin.ReadPath, time.Now, logger)
	}
	if store != nil && adminStore != nil && jwsVerifier != nil && appleNotifStore != nil {
		opts := []subscriptions.Option{subscriptions.WithShadow(ledger.shadow)}
		if ledger.primary != nil {
			opts = append(opts, subscriptions.WithPrimaryLookup(ledger.primary, store, ledger.tokens), subscriptions.WithLedger(ledger.primary))
		}
		if ledger.billing != nil {
			opts = append(opts, subscriptions.WithAppleActivationHook(ledger.billing.AppleActivated))
		}
		subscriptions.Routes(mux, jwsVerifier, store, adminStore, auth0, appleNotifStore, appleBundleID, appleEnvironments, notifier, time.Now, logger, opts...)
	}

	authed := auth.RequireAuth(validator, &dispatchMux{ServeMux: mux, dispatch: dispatch}, anonymousPatterns)
	chain := middleware.CORS(corsOrigins)(
		middleware.SecurityHeaders(
			middleware.ErrorBody(logger)(
				middleware.Recover(logger)(authed),
			),
		),
	)
	// RouteSpan must run inside the otelhttp span yet outermost among our own
	// middleware so it observes the final status. It takes mux because r.Pattern
	// is lost across the chain's context copies.
	chain = middleware.RouteSpan(mux)(chain)
	chain = middleware.RedactQuery(chain)
	instrumented := otelhttp.NewHandler(chain, "town-crier-api-go", otelhttp.WithFilter(middleware.TraceFilter))
	// StripForwardedFor must be outermost: otelhttp reads X-Forwarded-For when it
	// starts the span, so the header must be gone by then or the caller's IP lands
	// on the span.
	return middleware.StripForwardedFor(instrumented)
}
