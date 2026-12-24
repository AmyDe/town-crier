package uk.towncrierapp.data.auth

import com.auth0.android.Auth0
import com.auth0.android.authentication.AuthenticationException
import com.auth0.android.provider.WebAuthProvider
import com.auth0.android.result.Credentials
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import uk.towncrierapp.domain.auth.AuthSession
import uk.towncrierapp.domain.auth.AuthenticationService
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.UserProfile
import java.time.Clock

/**
 * Auth0 Android SDK implementation of [AuthenticationService].
 *
 * [auth0] is lazy: constructing a real `com.auth0.android.Auth0` touches
 * `android.text.TextUtils`, which crashes under plain JVM unit tests.
 */
@Suppress("LongParameterList")
// Each parameter is a separate leaf the composition root or a test supplies.
public class Auth0AuthenticationService(
    private val config: Auth0Config,
    private val credentialsStore: CredentialsStore,
    private val activityProvider: CurrentActivityProvider,
    private val auth0: Lazy<Auth0>,
    private val sessionCache: SessionCache,
    private val clock: Clock = Clock.systemUTC(),
    private val browserSignOut: BrowserSignOut = Auth0BrowserSignOut(activityProvider, auth0),
    private val browserSignIn: BrowserSignIn = Auth0BrowserSignIn(config, activityProvider, auth0),
) : AuthenticationService {
    // Held across every credentials-store read and write: the SDK saves a renewed token itself, so a sign-out
    // that did not wait for a renewal would be overwritten by it.
    private val storeLock = Mutex()

    @Suppress("SwallowedException", "TooGenericExceptionCaught")
    // The Keystore can fail in ways the SDK does not type, and a half-saved token must not survive.
    override suspend fun login(): AuthSession {
        val credentials = browserSignIn.signIn()
        return storeLock.withLock {
            try {
                credentialsStore.saveCredentials(credentials)
            } catch (e: Exception) {
                wipe()
                throw DomainError.AuthenticationFailed("Sign-in could not be saved", cause = e)
            }
            credentials.toAuthSession().also { sessionCache.store(it) }
        }
    }

    override suspend fun logout() {
        browserSignOut.signOut()
        clearLocalSession()
    }

    override suspend fun deleteAccount() {
        clearLocalSession()
        browserSignOut.signOut()
    }

    override suspend fun clearLocalSession() {
        withContext(NonCancellable) { storeLock.withLock { wipe() } }
    }

    @Suppress("SwallowedException", "TooGenericExceptionCaught")
    // Unreadable is the documented `null`.
    override suspend fun storedAccountId(): String? =
        storeLock.withLock {
            try {
                if (credentialsStore.hasValidCredentials()) credentialsStore.storedSubject() else null
            } catch (e: Exception) {
                null
            }
        }

    override suspend fun refreshSession(): AuthSession =
        storeLock.withLock {
            // A caller that gives up must not release the lock while the SDK is still renewing.
            withContext(NonCancellable) {
                val credentials = renewedCredentials()
                if (!JwtClaims.audienceMatches(credentials.accessToken, config.audience)) {
                    // Stored token targets a different API audience (env flip): still
                    // un-expired, but the new API would 401 it, so wipe and force a fresh login.
                    wipe()
                    throw DomainError.SessionExpired
                }
                credentials.toAuthSession().also { sessionCache.store(it) }
            }
        }

    override suspend fun currentSession(): AuthSession? {
        sessionCache.current(clock)?.let { return it }
        return sessionCache.currentOrLoad(clock) { storeLock.withLock { loadFromStore() } }
    }

    private suspend fun loadFromStore(): AuthSession? {
        // hasValidCredentials() already folds in refresh-token renewability, so
        // no separate canRenew() check is needed.
        if (!readingStore { credentialsStore.hasValidCredentials() }) return null
        val credentials = renewedCredentials()
        if (!JwtClaims.audienceMatches(credentials.accessToken, config.audience)) {
            // Fails open elsewhere (see JwtClaims.audienceMatches); a genuine
            // mismatch here means the token is unusable, so discard it.
            credentialsStore.clearQuietly()
            return null
        }
        return credentials.toAuthSession()
    }

    @Suppress("SwallowedException")
    // The store's failure is already classified; its cause adds nothing a caller can act on.
    private suspend fun renewedCredentials(): Credentials =
        try {
            readingStore { credentialsStore.credentials() }
        } catch (e: CredentialsStoreException.Unrecoverable) {
            wipe()
            throw DomainError.SessionExpired
        } catch (e: CredentialsStoreException.Transient) {
            // A network or Keystore hiccup: keep the credentials for a later try.
            throw DomainError.NetworkUnavailable
        }

    private suspend fun wipe() {
        credentialsStore.clearQuietly()
        sessionCache.clear()
    }
}

// Keeps the store's untyped failures inside the DomainError contract.
@Suppress("TooGenericExceptionCaught")
private inline fun <T> readingStore(block: () -> T): T =
    try {
        block()
    } catch (e: CancellationException) {
        throw e
    } catch (e: CredentialsStoreException) {
        throw e
    } catch (e: Exception) {
        throw DomainError.Unexpected("Credentials store failed", cause = e)
    }

@Suppress("SwallowedException", "TooGenericExceptionCaught")
// Sign-out must complete whatever the Keystore does.
private fun CredentialsStore.clearQuietly() {
    try {
        clearCredentials()
    } catch (e: Exception) {
        // Nothing to fall back to.
    }
}

/** The interactive half of sign-in. Throws [DomainError.AuthenticationFailed]. */
public fun interface BrowserSignIn {
    public suspend fun signIn(): Credentials
}

private class Auth0BrowserSignIn(
    private val config: Auth0Config,
    private val activityProvider: CurrentActivityProvider,
    private val auth0: Lazy<Auth0>,
) : BrowserSignIn {
    override suspend fun signIn(): Credentials {
        val activity =
            activityProvider.currentActivity()
                ?: throw DomainError.AuthenticationFailed("No active screen to present sign-in")
        return try {
            WebAuthProvider
                .login(auth0.value)
                .withScope(Auth0Config.SCOPE)
                .withAudience(config.audience)
                .await(activity)
        } catch (e: CancellationException) {
            throw e
        } catch (e: AuthenticationException) {
            throw DomainError.AuthenticationFailed(e.getDescription(), cause = e)
        }
    }
}

/** The remote half of sign-out: ends the browser's SSO session. Throws [DomainError.LogoutFailed]. */
public fun interface BrowserSignOut {
    public suspend fun signOut()
}

/** Without a foreground Activity there is no browser to open, so this does nothing and local sign-out proceeds. */
private class Auth0BrowserSignOut(
    private val activityProvider: CurrentActivityProvider,
    private val auth0: Lazy<Auth0>,
) : BrowserSignOut {
    override suspend fun signOut() {
        val activity = activityProvider.currentActivity() ?: return
        try {
            WebAuthProvider.logout(auth0.value).await(activity)
        } catch (e: CancellationException) {
            throw e
        } catch (e: AuthenticationException) {
            throw DomainError.LogoutFailed(e.getDescription(), cause = e)
        }
    }
}

private fun Credentials.toAuthSession(): AuthSession =
    AuthSession(
        accessToken = accessToken,
        idToken = idToken,
        expiresAt = expiresAt.toInstant(),
        userProfile =
            UserProfile(
                userId = JwtClaims.extractSubject(idToken) ?: JwtClaims.extractSubject(accessToken).orEmpty(),
                email = JwtClaims.extractEmail(idToken).orEmpty(),
                name = JwtClaims.extractName(idToken),
            ),
        subscriptionTier = JwtClaims.extractTier(accessToken),
    )
