package uk.towncrierapp.data.auth

import com.auth0.android.result.Credentials
import kotlinx.coroutines.CompletableDeferred

/** Hand-written fake for [CredentialsStore] — no real Keystore/Context involved. */
internal class FakeCredentialsStore(
    var hasValidCredentialsResult: Boolean = false,
    var credentialsResult: Result<Credentials> = Result.failure(CredentialsStoreException.Unrecoverable),
) : CredentialsStore {
    val saveCredentialsCalls: MutableList<Credentials> = mutableListOf()
    val clearCredentialsCalls: MutableList<Unit> = mutableListOf()

    var readFailure: Exception? = null
    var saveFailure: Exception? = null
    var clearFailure: Exception? = null

    override fun hasValidCredentials(): Boolean {
        readFailure?.let { throw it }
        return hasValidCredentialsResult
    }

    var storedSubjectResult: String? = null

    /** Suspends each [credentials] call until completed, to overlap it with a sign-out. */
    var credentialsGate: CompletableDeferred<Unit>? = null

    /** What the store holds, as the real SDK saves a renewed token itself. */
    var holdsCredentials: Boolean = true

    override fun storedSubject(): String? {
        readFailure?.let { throw it }
        return storedSubjectResult
    }

    override suspend fun credentials(): Credentials {
        credentialsGate?.await()
        val credentials = credentialsResult.getOrThrow()
        holdsCredentials = true
        return credentials
    }

    override fun saveCredentials(credentials: Credentials) {
        saveCredentialsCalls += credentials
        saveFailure?.let { throw it }
    }

    override fun clearCredentials() {
        clearCredentialsCalls += Unit
        clearFailure?.let { throw it }
        holdsCredentials = false
    }
}
