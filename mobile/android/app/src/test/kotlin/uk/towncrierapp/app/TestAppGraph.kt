package uk.towncrierapp.app

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import okhttp3.Call
import uk.towncrierapp.data.auth.CredentialsStore
import uk.towncrierapp.data.auth.CurrentActivityProvider
import java.io.File
import java.util.UUID

internal val noOpCallFactory = Call.Factory { error("this test makes no request") }

/** The whole composition root, with a real preferences file in [directory]. */
@Suppress("LongParameterList") // Test factory: every parameter defaults.
internal fun testAppGraph(
    directory: File,
    baseUrl: String = "https://api-dev.towncrierapp.uk",
    authAudience: String = baseUrl,
    callFactory: Call.Factory = noOpCallFactory,
    credentialsStore: CredentialsStore = NoOpCredentialsStore,
    push: PushPlatform = PushPlatform(NoPushTokenSource, isAvailable = false, clearNotifications = {}),
): AppGraph =
    AppGraph(
        baseUrl = baseUrl,
        authAudience = authAudience,
        auth0Tenant =
            Auth0Tenant(
                clientId = "client-id",
                domain = "towncrierapp.uk.auth0.com",
                scheme = "uk.towncrierapp.mobile",
            ),
        platform =
            AppPlatform(
                context = lazy { error("a plain JVM test has no Context") },
                preferences =
                    PreferenceDataStoreFactory.create { File(directory, "${UUID.randomUUID()}.preferences_pb") },
                cacheDir = directory,
                credentialsStore = credentialsStore,
                activityProvider = CurrentActivityProvider { null },
                push = push,
            ),
        build = AppBuild("0.1.0", 7),
        options = AppGraphOptions(callFactory = callFactory),
    )
