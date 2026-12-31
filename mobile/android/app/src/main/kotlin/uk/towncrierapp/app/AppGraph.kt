package uk.towncrierapp.app

import com.auth0.android.Auth0
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import okhttp3.Call
import uk.towncrierapp.data.api.AnonymousApiClient
import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.data.api.OkHttpTransport
import uk.towncrierapp.data.api.townCrierCallFactory
import uk.towncrierapp.data.auth.Auth0AuthenticationService
import uk.towncrierapp.data.auth.Auth0Config
import uk.towncrierapp.data.auth.Auth0SignInRelay
import uk.towncrierapp.data.auth.CurrentActivityProvider
import uk.towncrierapp.data.auth.DataStoreSessionKeyStore
import uk.towncrierapp.data.auth.SessionCache
import uk.towncrierapp.data.profile.ApiUserProfileRepository
import uk.towncrierapp.data.subscriptions.DataStoreSubscriptionTierCache
import uk.towncrierapp.domain.auth.AuthenticationService
import uk.towncrierapp.domain.auth.SessionKeyStore
import uk.towncrierapp.domain.profile.UserProfileRepository
import uk.towncrierapp.domain.subscriptions.PurchaseSync
import uk.towncrierapp.domain.subscriptions.SubscriptionTierCache
import uk.towncrierapp.presentation.auth.AuthCoordinator
import uk.towncrierapp.presentation.auth.SubscriptionTierResolver
import uk.towncrierapp.presentation.session.ActivityHosts
import uk.towncrierapp.presentation.session.SessionController
import uk.towncrierapp.presentation.sharing.PendingLinkHolder
import java.time.Clock

/** One Auth0 application serves every flavor; only [AppGraph.authAudience] differs. */
internal data class Auth0Tenant(
    val clientId: String,
    val domain: String,
    val scheme: String,
)

internal class AppGraphOptions(
    val enableDebugLogging: Boolean = false,
    val callFactory: Call.Factory = townCrierCallFactory(),
    val scope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Default),
    val clock: Clock = Clock.systemUTC(),
)

internal data class AppBuild(
    val versionName: String,
    val versionCode: Int,
)

/**
 * The composition root. It wires the shared core (HTTP, authentication, session, account data) and holds one
 * graph per feature; a feature's own ports are wired in that feature's graph.
 */
internal class AppGraph(
    val baseUrl: String,
    auth0Tenant: Auth0Tenant,
    platform: AppPlatform,
    build: AppBuild,
    options: AppGraphOptions = AppGraphOptions(),
    // Separate from baseUrl because the local flavor calls a local API that validates the dev audience.
    val authAudience: String = baseUrl,
) {
    val currentVersion: String = build.versionName

    val displayVersion: String = "${build.versionName} (${build.versionCode})"

    val activityProvider: CurrentActivityProvider = platform.activityProvider

    val storage: LocalStorage = platform.localStorage

    val signInRelay: Auth0SignInRelay = Auth0SignInRelay()

    val authenticationService: AuthenticationService =
        Auth0AuthenticationService(
            config =
                Auth0Config(
                    clientId = auth0Tenant.clientId,
                    domain = auth0Tenant.domain,
                    audience = authAudience,
                    scheme = auth0Tenant.scheme,
                ),
            credentialsStore = platform.credentialsStore,
            activityProvider = platform.activityProvider,
            auth0 = lazy { Auth0.getInstance(auth0Tenant.clientId, auth0Tenant.domain) },
            sessionCache = SessionCache(options.scope),
            clock = options.clock,
            signInRelay = signInRelay,
        )

    val pendingLinkHolder: PendingLinkHolder = PendingLinkHolder()

    private val tierCache: SubscriptionTierCache =
        storage.accountStore(::DataStoreSubscriptionTierCache) { clear() }

    private val sessionKeys: SessionKeyStore =
        storage.accountStore(::DataStoreSessionKeyStore) { clear() }

    val sessionController: SessionController =
        SessionController(authenticationService, pendingLinkHolder, storage.accountData, sessionKeys)

    val activityHosts: ActivityHosts = ActivityHosts(sessionController::releaseViewModels)

    private val transport =
        OkHttpTransport(options.callFactory, "TownCrierAndroid/${build.versionName} (${build.versionCode})")

    private val core =
        AppCore(
            platform = platform,
            storage = storage,
            apiClient =
                ApiClient(
                    baseUrl = baseUrl,
                    transport = transport,
                    authService = authenticationService,
                    enableDebugLogging = options.enableDebugLogging,
                    sessionExpiry = sessionController,
                ),
            anonymousApiClient = AnonymousApiClient(baseUrl, transport, options.enableDebugLogging),
            transport = transport,
            options = options,
        )

    val userProfileRepository: UserProfileRepository = ApiUserProfileRepository(core.apiClient)

    val anonymous = AnonymousGraph(core)
    val applications = ApplicationsGraph(core)
    val saved = SavedGraph(core)
    val sharing = SharingGraph(core)
    val watchZones = WatchZonesGraph(core)
    val map = MapGraph(core)
    val onboarding = OnboardingGraph(core)
    val settings = SettingsGraph(core)
    val legal = LegalGraph(core)
    val reviewPrompt = ReviewPromptGraph(core)
    val forceUpdate = ForceUpdateGraph(core)
    val push = PushGraph(core, sessionController::currentSessionToken)
    val webhooks = WebhooksGraph(core)
    val billing = BillingGraph(core)

    /** One per signed-in account. */
    fun newAuthCoordinator(purchases: PurchaseSync): AuthCoordinator =
        AuthCoordinator(
            SubscriptionTierResolver(authenticationService, userProfileRepository, tierCache, purchases),
            watchZones.repository,
            onboarding.repository,
            onOnboardingRequired = reviewPrompt.tracker::suppressThisSession,
        )
}
