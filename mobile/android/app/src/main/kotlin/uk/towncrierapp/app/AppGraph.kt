package uk.towncrierapp.app

import com.auth0.android.Auth0
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.SupervisorJob
import okhttp3.Call
import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.data.api.OkHttpTransport
import uk.towncrierapp.data.api.townCrierCallFactory
import uk.towncrierapp.data.applications.ApiNotificationStateRepository
import uk.towncrierapp.data.applications.ApiPlanningApplicationRepository
import uk.towncrierapp.data.applications.ApiSavedApplicationRepository
import uk.towncrierapp.data.applications.InMemoryApplicationCacheStore
import uk.towncrierapp.data.auth.Auth0AuthenticationService
import uk.towncrierapp.data.auth.Auth0Config
import uk.towncrierapp.data.auth.CredentialsStore
import uk.towncrierapp.data.auth.CurrentActivityProvider
import uk.towncrierapp.data.auth.SessionCache
import uk.towncrierapp.data.legal.LegalDocumentAssetReader
import uk.towncrierapp.data.legal.LegalDocumentLoader
import uk.towncrierapp.data.profile.ApiUserProfileRepository
import uk.towncrierapp.data.versionconfig.ApiVersionConfigService
import uk.towncrierapp.data.watchzones.ApiPostcodeGeocoder
import uk.towncrierapp.data.watchzones.ApiWatchZoneRepository
import uk.towncrierapp.data.watchzones.ApiZonePreferencesRepository
import uk.towncrierapp.domain.applications.ApplicationCacheStore
import uk.towncrierapp.domain.applications.ApplicationListPreferencesStore
import uk.towncrierapp.domain.applications.NotificationStateRepository
import uk.towncrierapp.domain.applications.OfflineAwareRepository
import uk.towncrierapp.domain.applications.PlanningApplicationRepository
import uk.towncrierapp.domain.applications.SavedApplicationRepository
import uk.towncrierapp.domain.auth.AccountErasureMarker
import uk.towncrierapp.domain.auth.AuthenticationService
import uk.towncrierapp.domain.devicetoken.DeviceTokenRepository
import uk.towncrierapp.domain.legal.LegalDocumentRepository
import uk.towncrierapp.domain.map.MapPreferencesStore
import uk.towncrierapp.domain.onboarding.OnboardingRepository
import uk.towncrierapp.domain.profile.UserProfileRepository
import uk.towncrierapp.domain.reviewprompt.ReviewPromptStore
import uk.towncrierapp.domain.settings.AppearanceStore
import uk.towncrierapp.domain.subscriptions.SubscriptionTierCache
import uk.towncrierapp.domain.versionconfig.VersionConfigService
import uk.towncrierapp.domain.watchzones.PostcodeGeocoder
import uk.towncrierapp.domain.watchzones.WatchZoneRepository
import uk.towncrierapp.domain.watchzones.ZonePreferencesRepository
import uk.towncrierapp.presentation.appearance.AppearanceCoordinator
import uk.towncrierapp.presentation.auth.AuthCoordinator
import uk.towncrierapp.presentation.reviewprompt.ReviewPromptTracker
import uk.towncrierapp.presentation.session.AccountData
import uk.towncrierapp.presentation.session.ActivityHosts
import uk.towncrierapp.presentation.session.SessionController
import uk.towncrierapp.presentation.sharing.PendingLinkHolder
import java.time.Clock

/** One Auth0 application serves every flavor; only [AppGraph.authAudience] differs. */
public data class Auth0Tenant(
    val clientId: String,
    val domain: String,
)

public class SettingsLeaves(
    public val appearanceStore: AppearanceStore,
    public val reviewPromptStore: ReviewPromptStore,
    public val legalDocumentAssetReader: LegalDocumentAssetReader,
    public val deleteExportedData: suspend () -> Unit,
)

public class PreferenceStores(
    public val applicationListPreferencesStore: ApplicationListPreferencesStore,
    public val onboardingRepository: OnboardingRepository,
    public val mapPreferencesStore: MapPreferencesStore,
    public val accountErasureMarker: AccountErasureMarker,
)

/** The leaves that need a real `Context`, passed in as interfaces so [AppGraph] stays a pure-JVM type. */
public class AndroidLeaves(
    public val credentialsStore: CredentialsStore,
    public val activityProvider: CurrentActivityProvider,
    public val tierCache: SubscriptionTierCache,
    public val preferenceStores: PreferenceStores,
    public val settingsLeaves: SettingsLeaves,
)

public class AppGraphOptions(
    public val enableDebugLogging: Boolean = false,
    public val callFactory: Call.Factory = townCrierCallFactory(),
    public val scope: CoroutineScope = CoroutineScope(SupervisorJob() + Dispatchers.Default),
    public val clock: Clock = Clock.systemUTC(),
)

public data class AppBuild(
    val versionName: String,
    val versionCode: Int,
)

/** The composition root: the one place the dependency graph is wired. */
public class AppGraph(
    public val baseUrl: String,
    auth0Tenant: Auth0Tenant,
    androidLeaves: AndroidLeaves,
    build: AppBuild,
    options: AppGraphOptions = AppGraphOptions(),
    // Separate from baseUrl because the local flavor calls a local API that validates the dev audience.
    public val authAudience: String = baseUrl,
) {
    public val currentVersion: String = build.versionName

    private val transport =
        OkHttpTransport(options.callFactory, "TownCrierAndroid/${build.versionName} (${build.versionCode})")

    public val activityProvider: CurrentActivityProvider = androidLeaves.activityProvider

    public val authenticationService: AuthenticationService =
        Auth0AuthenticationService(
            config = Auth0Config(clientId = auth0Tenant.clientId, domain = auth0Tenant.domain, audience = authAudience),
            credentialsStore = androidLeaves.credentialsStore,
            activityProvider = androidLeaves.activityProvider,
            auth0 = lazy { Auth0.getInstance(auth0Tenant.clientId, auth0Tenant.domain) },
            sessionCache = SessionCache(options.scope),
            clock = options.clock,
        )

    public val pendingLinkHolder: PendingLinkHolder = PendingLinkHolder()

    public val applicationCacheStore: ApplicationCacheStore = InMemoryApplicationCacheStore()

    public val applicationListPreferencesStore: ApplicationListPreferencesStore =
        androidLeaves.preferenceStores.applicationListPreferencesStore

    public val mapPreferencesStore: MapPreferencesStore = androidLeaves.preferenceStores.mapPreferencesStore

    public val onboardingRepository: OnboardingRepository = androidLeaves.preferenceStores.onboardingRepository

    private val tierCache: SubscriptionTierCache = androidLeaves.tierCache

    public val reviewPromptTracker: ReviewPromptTracker =
        ReviewPromptTracker(
            store = androidLeaves.settingsLeaves.reviewPromptStore,
            requester = PlayReviewRequester(activityProvider),
            clock = options.clock,
        )

    public val sessionController: SessionController =
        SessionController(
            authService = authenticationService,
            pendingLinkHolder = pendingLinkHolder,
            accountData =
                AccountData(
                    tierCache = tierCache,
                    onboardingRepository = onboardingRepository,
                    applicationListPreferences = applicationListPreferencesStore,
                    mapPreferences = mapPreferencesStore,
                    applicationCache = applicationCacheStore,
                    erasureMarker = androidLeaves.preferenceStores.accountErasureMarker,
                ) {
                    reviewPromptTracker.resetSession()
                    androidLeaves.settingsLeaves.deleteExportedData()
                },
        )

    public val activityHosts: ActivityHosts = ActivityHosts(sessionController::releaseViewModels)

    private val apiClient =
        ApiClient(
            baseUrl = baseUrl,
            transport = transport,
            authService = authenticationService,
            enableDebugLogging = options.enableDebugLogging,
            sessionExpiry = sessionController,
        )

    public val userProfileRepository: UserProfileRepository = ApiUserProfileRepository(apiClient)

    // Anonymous, pre-login — shares the same raw transport but never goes
    // through ApiClient (which always requires a session first).
    public val versionConfigService: VersionConfigService = ApiVersionConfigService(baseUrl, transport)

    public val watchZoneRepository: WatchZoneRepository = ApiWatchZoneRepository(apiClient)

    /** One per signed-in account. */
    public fun newAuthCoordinator(): AuthCoordinator =
        AuthCoordinator(
            authenticationService,
            userProfileRepository,
            tierCache,
            watchZoneRepository,
            onboardingRepository,
            onOnboardingRequired = reviewPromptTracker::suppressThisSession,
        )

    public val zonePreferencesRepository: ZonePreferencesRepository = ApiZonePreferencesRepository(apiClient)

    public val postcodeGeocoder: PostcodeGeocoder = ApiPostcodeGeocoder(apiClient)

    public val planningApplicationRepository: PlanningApplicationRepository =
        ApiPlanningApplicationRepository(apiClient)

    public val offlineAwareApplicationRepository: OfflineAwareRepository =
        OfflineAwareRepository(
            remote = planningApplicationRepository,
            cache = applicationCacheStore,
            clock = options.clock,
        )

    public val savedApplicationRepository: SavedApplicationRepository = ApiSavedApplicationRepository(apiClient)

    public val notificationStateRepository: NotificationStateRepository = ApiNotificationStateRepository(apiClient)

    public val appearanceCoordinator: AppearanceCoordinator =
        AppearanceCoordinator(androidLeaves.settingsLeaves.appearanceStore)

    public val legalDocumentRepository: LegalDocumentRepository =
        LegalDocumentLoader(androidLeaves.settingsLeaves.legalDocumentAssetReader)

    // No real device-token registration exists yet, so `null` makes sign-out and
    // deletion token removal a no-op.
    public val deviceTokenRepository: DeviceTokenRepository? = null
}
