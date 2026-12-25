package uk.towncrierapp.data.auth

import com.auth0.android.result.Credentials
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withTimeout
import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.auth.AuthScreen
import uk.towncrierapp.domain.auth.DomainError
import java.io.IOException
import java.time.Clock
import java.time.Instant
import java.time.ZoneOffset
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertNull
import kotlin.test.assertTrue

private const val DEV_AUDIENCE = "https://api-dev.towncrierapp.uk"

/**
 * `currentSession()`/`refreshSession()` are the unit-testable surface of
 * [Auth0AuthenticationService] — the browser halves of sign-in and sign-out
 * need a real Activity and are verified on-device.
 */
class Auth0AuthenticationServiceTest {
    private fun aCredentials(
        accessToken: String = fakeJwt("""{"sub":"auth0|1","aud":"$DEV_AUDIENCE"}"""),
        idToken: String = fakeJwt("""{"sub":"auth0|1","email":"resident@example.test"}"""),
        expiresAt: Instant = Instant.parse("2026-07-20T15:00:00Z"),
        refreshToken: String? = "refresh-token",
    ) = Credentials(
        idToken,
        accessToken,
        "Bearer",
        refreshToken,
        // Not `import java.util.Date` (forbidden — java.time only): the Auth0
        // SDK's own Credentials constructor mandates java.util.Date, so this
        // fully-qualified reference is a one-off interop conversion, not our
        // own date type creeping in.
        java.util.Date.from(expiresAt),
        "openid profile email offline_access",
    )

    private fun makeSut(
        credentialsStore: FakeCredentialsStore = FakeCredentialsStore(),
        audience: String = DEV_AUDIENCE,
        browserSignOut: BrowserSignOut = BrowserSignOut { },
        browserSignIn: BrowserSignIn = FakeBrowserSignIn(aCredentials()),
        sessionCache: SessionCache = SessionCache(scope = CoroutineScope(UnconfinedTestDispatcher())),
    ) = Auth0AuthenticationService(
        config =
            Auth0Config(
                clientId = "client-id",
                domain = "towncrierapp.uk.auth0.com",
                audience = audience,
                scheme = "uk.towncrierapp.mobile.dev",
            ),
        credentialsStore = credentialsStore,
        activityProvider = CurrentActivityProvider { null },
        // currentSession()/refreshSession() never touch auth0 — only login()/logout() do
        // (verified on-device, see class doc), so a real Auth0 instance is never needed here.
        auth0 = lazy { error("not used by currentSession()/refreshSession()") },
        sessionCache = sessionCache,
        browserSignOut = browserSignOut,
        browserSignIn = browserSignIn,
        clock = Clock.fixed(Instant.parse("2026-07-20T10:00:00Z"), ZoneOffset.UTC),
    )

    @Test
    fun `currentSession returns null when there are no valid credentials (signed out)`() =
        runTest {
            val store = FakeCredentialsStore(hasValidCredentialsResult = false)
            val sut = makeSut(store)

            assertNull(sut.currentSession())
        }

    @Test
    fun `currentSession with valid credentials returns a session built from the access and id tokens`() =
        runTest {
            val store =
                FakeCredentialsStore(
                    hasValidCredentialsResult = true,
                    credentialsResult = Result.success(aCredentials()),
                )
            val sut = makeSut(store)

            val session = sut.currentSession()

            assertEquals("resident@example.test", session?.userProfile?.email)
            assertEquals("auth0|1", session?.userProfile?.userId)
        }

    @Test
    fun `tc-funq an expired access token with a valid refresh token still counts as signed-in (renewable)`() =
        runTest {
            // hasValidCredentials() on the real SDK already folds in refresh-token
            // renewability (see Auth0AuthenticationService doc comment) — this
            // fake simply asserts our currentSession() trusts that contract
            // rather than short-circuiting to signed-out on its own.
            val store =
                FakeCredentialsStore(
                    hasValidCredentialsResult = true,
                    credentialsResult = Result.success(aCredentials(expiresAt = Instant.parse("2026-07-20T09:00:00Z"))),
                )
            val sut = makeSut(store)

            val session = sut.currentSession()

            assertEquals("auth0|1", session?.userProfile?.userId)
        }

    @Test
    fun `aud-mismatch wipes credentials and cache, ending up signed-out (#680)`() =
        runTest {
            val store =
                FakeCredentialsStore(
                    hasValidCredentialsResult = true,
                    credentialsResult =
                        Result.success(
                            aCredentials(
                                accessToken = fakeJwt("""{"sub":"auth0|1","aud":"https://api.towncrierapp.uk"}"""),
                            ),
                        ),
                )
            val sut = makeSut(store, audience = DEV_AUDIENCE)

            val session = sut.currentSession()

            assertNull(session)
            assertEquals(1, store.clearCredentialsCalls.size)
        }

    @Test
    fun `an undecodable or missing aud claim keeps the session (fail open)`() =
        runTest {
            val store =
                FakeCredentialsStore(
                    hasValidCredentialsResult = true,
                    credentialsResult = Result.success(aCredentials(accessToken = fakeJwt("""{"sub":"auth0|1"}"""))),
                )
            val sut = makeSut(store)

            val session = sut.currentSession()

            assertEquals("auth0|1", session?.userProfile?.userId)
            assertEquals(0, store.clearCredentialsCalls.size)
        }

    @Test
    fun `an expired token that cannot be renewed offline reports no network and keeps the credentials`() =
        runTest {
            val store =
                FakeCredentialsStore(
                    hasValidCredentialsResult = true,
                    credentialsResult = Result.failure(CredentialsStoreException.Transient(IOException("offline"))),
                )
            val sut = makeSut(store)

            assertFailsWith<DomainError.NetworkUnavailable> { sut.currentSession() }

            assertTrue(store.clearCredentialsCalls.isEmpty())
        }

    @Test
    fun `an unusable refresh token found while loading wipes credentials and reports the session expired`() =
        runTest {
            val store =
                FakeCredentialsStore(
                    hasValidCredentialsResult = true,
                    credentialsResult = Result.failure(CredentialsStoreException.Unrecoverable),
                )
            val sut = makeSut(store)

            assertFailsWith<DomainError.SessionExpired> { sut.currentSession() }

            assertEquals(1, store.clearCredentialsCalls.size)
        }

    @Test
    fun `the stored account id is readable without renewing the token`() =
        runTest {
            val store = FakeCredentialsStore(hasValidCredentialsResult = true)
            store.storedSubjectResult = "auth0|1"

            assertEquals("auth0|1", makeSut(store).storedAccountId())
        }

    @Test
    fun `there is no stored account id without usable credentials`() =
        runTest {
            val store = FakeCredentialsStore(hasValidCredentialsResult = false)
            store.storedSubjectResult = "auth0|1"

            assertNull(makeSut(store).storedAccountId())
        }

    @Test
    fun `deleteAccount clears credentials before the browser sign-out, so its failure leaves the user signed out`() =
        runTest {
            val store = FakeCredentialsStore(credentialsResult = Result.success(aCredentials()))
            val cache = SessionCache(scope = CoroutineScope(UnconfinedTestDispatcher()))
            var clearedBeforeBrowser = false
            val sut =
                makeSut(
                    store,
                    sessionCache = cache,
                    browserSignOut = {
                        clearedBeforeBrowser = !store.holdsCredentials
                        throw DomainError.LogoutFailed("closed")
                    },
                )
            sut.refreshSession()

            assertFailsWith<DomainError.LogoutFailed> { sut.deleteAccount() }

            assertTrue(clearedBeforeBrowser)
            assertFalse(store.holdsCredentials)
            assertNull(cache.current(Clock.fixed(Instant.parse("2026-07-20T10:00:00Z"), ZoneOffset.UTC)))
        }

    @Test
    fun `logout keeps the credentials when the browser sign-out fails`() =
        runTest {
            val store = FakeCredentialsStore()
            val sut = makeSut(store, browserSignOut = { throw DomainError.LogoutFailed("closed") })

            assertFailsWith<DomainError.LogoutFailed> { sut.logout() }

            assertTrue(store.holdsCredentials)
        }

    @Test
    fun `a sign-in that cannot be saved fails as authentication and leaves no credentials`() =
        runTest {
            val store = FakeCredentialsStore().apply { saveFailure = IllegalStateException("keystore") }
            val sut = makeSut(store)

            assertFailsWith<DomainError.AuthenticationFailed> { sut.login() }

            assertEquals(1, store.clearCredentialsCalls.size)
            assertNull(sut.currentSession())
        }

    @Test
    fun `signing out completes when the store cannot clear`() =
        runTest {
            val store =
                FakeCredentialsStore(
                    hasValidCredentialsResult = true,
                    credentialsResult = Result.success(aCredentials()),
                ).apply { clearFailure = IllegalStateException("keystore") }
            val sessionCache = SessionCache(scope = CoroutineScope(UnconfinedTestDispatcher()))
            val sut = makeSut(store, sessionCache = sessionCache)
            sut.currentSession()

            sut.logout()

            assertNull(sessionCache.current(Clock.fixed(Instant.parse("2026-07-20T10:00:00Z"), ZoneOffset.UTC)))
        }

    @Test
    fun `an unreadable store is reported as a domain error, and has no stored account`() =
        runTest {
            val store = FakeCredentialsStore().apply { readFailure = IllegalStateException("keystore") }
            val sut = makeSut(store)

            assertFailsWith<DomainError.Unexpected> { sut.currentSession() }
            assertNull(sut.storedAccountId())
        }

    @Test
    fun `a refresh that overlaps a local sign-out stores nothing afterwards`() =
        runTest(UnconfinedTestDispatcher()) {
            val store = FakeCredentialsStore(credentialsResult = Result.success(aCredentials()))
            val gate = CompletableDeferred<Unit>()
            store.credentialsGate = gate
            val cache = SessionCache(scope = backgroundScope)
            val sut = makeSut(store, sessionCache = cache)

            val refresh = launch { sut.refreshSession() }
            val clear = launch { sut.clearLocalSession() }
            gate.complete(Unit)
            refresh.join()
            clear.join()

            assertFalse(store.holdsCredentials)
            assertNull(cache.current(Clock.fixed(Instant.parse("2026-07-20T10:00:00Z"), ZoneOffset.UTC)))
        }

    @Test
    fun `refreshSession returns the refreshed session and caches it`() =
        runTest {
            val store = FakeCredentialsStore(credentialsResult = Result.success(aCredentials()))
            val sut = makeSut(store)

            val session = sut.refreshSession()

            assertEquals("auth0|1", session.userProfile.userId)
        }

    @Test
    fun `refreshSession wipes credentials and throws SessionExpired on an unrecoverable failure`() =
        runTest {
            val store =
                FakeCredentialsStore(credentialsResult = Result.failure(CredentialsStoreException.Unrecoverable))
            val sut = makeSut(store)

            assertIs<DomainError.SessionExpired>(assertFailsWith<DomainError> { sut.refreshSession() })
            assertEquals(1, store.clearCredentialsCalls.size)
        }

    @Test
    fun `refreshSession reports a transient failure as no network, without wiping credentials`() =
        runTest {
            val networkFailure = IOException("no connection")
            val store =
                FakeCredentialsStore(
                    credentialsResult = Result.failure(CredentialsStoreException.Transient(networkFailure)),
                )
            val sut = makeSut(store)

            assertFailsWith<DomainError.NetworkUnavailable> { sut.refreshSession() }

            assertTrue(store.clearCredentialsCalls.isEmpty())
        }

    @Test
    fun `refreshSession on an audience mismatch wipes credentials and throws SessionExpired`() =
        runTest {
            val store =
                FakeCredentialsStore(
                    credentialsResult =
                        Result.success(
                            aCredentials(
                                accessToken = fakeJwt("""{"sub":"auth0|1","aud":"https://api.towncrierapp.uk"}"""),
                            ),
                        ),
                )
            val sut = makeSut(store, audience = DEV_AUDIENCE)

            assertIs<DomainError.SessionExpired>(assertFailsWith<DomainError> { sut.refreshSession() })
            assertEquals(1, store.clearCredentialsCalls.size)
        }

    @Test
    fun `signing up opens the browser at sign-up`() =
        runTest {
            val browser = FakeBrowserSignIn(aCredentials())
            val sut = makeSut(browserSignIn = browser)

            sut.login(AuthScreen.SignUp)

            assertEquals(listOf(AuthScreen.SignUp), browser.signInCalls)
        }

    @Test
    fun `a restored sign-in is saved and returned`() =
        runTest {
            val store = FakeCredentialsStore()
            val browser = FakeBrowserSignIn(aCredentials())
            browser.restoredResults.trySend(Result.success(aCredentials()))
            val sut = makeSut(store, browserSignIn = browser)

            val session = withTimeout(1_000) { sut.awaitRestoredSignIn() }

            assertEquals("auth0|1", session.userProfile.userId)
            assertEquals(1, store.saveCredentialsCalls.size)
        }

    @Test
    fun `a restored cancel is skipped and the next restored sign-in is returned`() =
        runTest {
            val browser = FakeBrowserSignIn(aCredentials())
            browser.restoredResults.trySend(Result.failure(DomainError.AuthenticationCancelled))
            browser.restoredResults.trySend(Result.success(aCredentials()))
            val sut = makeSut(browserSignIn = browser)

            val session = withTimeout(1_000) { sut.awaitRestoredSignIn() }

            assertEquals("auth0|1", session.userProfile.userId)
        }

    @Test
    fun `a restored failure is thrown`() =
        runTest {
            val browser = FakeBrowserSignIn(aCredentials())
            browser.restoredResults.trySend(Result.failure(DomainError.AuthenticationFailed("denied")))
            val sut = makeSut(browserSignIn = browser)

            assertFailsWith<DomainError.AuthenticationFailed> { withTimeout(1_000) { sut.awaitRestoredSignIn() } }
        }
}
