package uk.towncrierapp.app

import android.app.Application
import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.preferencesDataStore
import com.auth0.android.Auth0
import com.auth0.android.authentication.AuthenticationAPIClient
import com.auth0.android.authentication.storage.SecureCredentialsManager
import com.auth0.android.authentication.storage.SharedPreferencesStorage
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.MainScope
import kotlinx.coroutines.launch
import uk.towncrierapp.data.api.townCrierCallFactory
import uk.towncrierapp.data.auth.SecureCredentialsManagerStore
import uk.towncrierapp.mobile.BuildConfig

// One tenant for every flavor; only the audience (BuildConfig.AUTH0_AUDIENCE) differs.
internal const val AUTH0_CLIENT_ID = "2HHUYWnJ3q37a6Elv0cqyFVGbGIbqx34"
internal const val AUTH0_DOMAIN = "towncrierapp.uk.auth0.com"

// The build sets the manifest's callback scheme from the same applicationId.
internal const val AUTH0_SCHEME = BuildConfig.APPLICATION_ID

private val Context.preferences: DataStore<Preferences> by preferencesDataStore(name = "town_crier_preferences")

/** Builds the process's [AppGraph] from the leaves that need a real `Context`. */
public class TownCrierApplication : Application() {
    internal lateinit var appGraph: AppGraph
        private set

    // Lives as long as the process, as push work outlives any screen.
    internal val mainScope: CoroutineScope = MainScope()

    override fun onCreate() {
        super.onCreate()

        val activityTracker = CurrentActivityTracker()
        registerActivityLifecycleCallbacks(activityTracker)

        val auth0 = Auth0.getInstance(AUTH0_CLIENT_ID, AUTH0_DOMAIN)
        val credentialsManager =
            SecureCredentialsManager(AuthenticationAPIClient(auth0), this, SharedPreferencesStorage(this))

        val apiCalls = townCrierCallFactory()
        watchDefaultNetwork(apiCalls)

        appGraph =
            AppGraph(
                baseUrl = BuildConfig.API_BASE_URL,
                authAudience = BuildConfig.AUTH0_AUDIENCE,
                auth0Tenant = Auth0Tenant(AUTH0_CLIENT_ID, AUTH0_DOMAIN, AUTH0_SCHEME),
                platform =
                    AppPlatform(
                        context = lazyOf(this),
                        preferences = preferences,
                        cacheDir = cacheDir,
                        credentialsStore = SecureCredentialsManagerStore(credentialsManager),
                        activityProvider = activityTracker,
                        push = pushPlatform(this),
                    ),
                build = AppBuild(BuildConfig.VERSION_NAME, BuildConfig.VERSION_CODE),
                options = AppGraphOptions(enableDebugLogging = BuildConfig.DEBUG, callFactory = apiCalls),
            )

        // Registered after the tracker of the current activity, which a prompt needs.
        registerActivityLifecycleCallbacks(
            ForegroundSignals(appGraph.reviewPrompt.tracker, appGraph.push.registration::retryIfFailed),
        )
        mainScope.launch { appGraph.push.follow(appGraph.sessionController.state) }
    }
}
