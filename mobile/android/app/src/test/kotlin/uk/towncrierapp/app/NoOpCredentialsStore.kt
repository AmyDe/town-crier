package uk.towncrierapp.app

import com.auth0.android.result.Credentials
import uk.towncrierapp.data.auth.CredentialsStore

internal object NoOpCredentialsStore : CredentialsStore {
    override fun hasValidCredentials(): Boolean = false

    override suspend fun credentials(): Credentials = error("there are no credentials in a JVM test")

    override fun storedSubject(): String? = null

    override fun saveCredentials(credentials: Credentials) = Unit

    override fun clearCredentials() = Unit
}
