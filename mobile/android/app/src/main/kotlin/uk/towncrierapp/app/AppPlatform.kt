package uk.towncrierapp.app

import android.content.Context
import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import uk.towncrierapp.data.auth.CredentialsStore
import uk.towncrierapp.data.auth.CurrentActivityProvider
import java.io.File

/**
 * What only Android can provide, passed in so that [AppGraph] builds on a plain JVM. [context] is for SDKs that
 * need one and is lazy because unit tests have none, so resolve it on first use rather than while wiring.
 */
internal class AppPlatform(
    val context: Lazy<Context>,
    private val preferences: DataStore<Preferences>,
    val cacheDir: File,
    val credentialsStore: CredentialsStore,
    val activityProvider: CurrentActivityProvider,
    val push: PushPlatform,
) {
    // One instance, because erase steps registered on a second one would never run.
    val localStorage: LocalStorage = LocalStorage(preferences)
}
