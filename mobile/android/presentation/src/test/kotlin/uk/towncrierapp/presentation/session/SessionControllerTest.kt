package uk.towncrierapp.presentation.session

import androidx.lifecycle.ViewModel
import androidx.lifecycle.ViewModelProvider
import androidx.lifecycle.viewModelScope
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.Job
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.anonymous.anAnonymousArea
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.auth.aUserProfile
import uk.towncrierapp.domain.auth.anAuthSession
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.sharing.DeepLink
import java.io.IOException
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertIs
import kotlin.test.assertNotSame
import kotlin.test.assertNull
import kotlin.test.assertSame
import kotlin.test.assertTrue

private class ProbeViewModel : ViewModel() {
    var cleared = false
    val job: Job = viewModelScope.launch { awaitCancellation() }

    override fun onCleared() {
        cleared = true
    }
}

private fun AccountScope.probe(): ProbeViewModel =
    ViewModelProvider.create(this, viewModelFactory { initializer { ProbeViewModel() } })[ProbeViewModel::class]

private fun aSessionFor(userId: String) = anAuthSession(userProfile = aUserProfile(userId = userId))

@OptIn(ExperimentalCoroutinesApi::class)
@ExtendWith(MainDispatcherExtension::class)
class SessionControllerTest {
    private val link = DeepLink.ShareApplication(authoritySlug = "camden", ref = "24/0001")

    private fun SessionHarness.seedAccountData() {
        tierCache.stored = SubscriptionTier.PRO
        onboarding.complete = true
        listPreferences.storedZoneId = WatchZoneId("wz-a")
        mapPreferences.storedZoneId = WatchZoneId("wz-a")
    }

    private fun SessionHarness.assertNoAccountData() {
        assertNull(tierCache.stored)
        assertEquals(false, onboarding.complete)
        assertNull(listPreferences.storedZoneId)
        assertNull(mapPreferences.storedZoneId)
        assertTrue(otherErasures > 0)
    }

    @Test
    fun `the session is restoring until restore has run`() {
        assertEquals(SessionState.Restoring, SessionHarness().controller.state.value)
    }

    @Test
    fun `restore signs a stored session straight in and keeps its data`() =
        runTest {
            val harness = SessionHarness(FakeAuthenticationService(aSessionFor("auth0|a")))
            harness.seedAccountData()

            harness.controller.restore()

            assertEquals("auth0|a", harness.account.accountId)
            assertEquals(SubscriptionTier.PRO, harness.tierCache.stored)
        }

    @Test
    fun `restoring twice keeps the same account scope`() =
        runTest {
            val harness = SessionHarness()
            harness.controller.restore()
            val first = harness.account

            harness.controller.restore()

            assertSame(first, harness.account)
        }

    @Test
    fun `a cold start offline with stored credentials stays signed in`() =
        runTest {
            val authService =
                FakeAuthenticationService().apply {
                    currentSessionFailure = DomainError.NetworkUnavailable
                    storedAccountIdResult = "auth0|a"
                }
            val harness = SessionHarness(authService)

            harness.controller.restore()

            assertEquals("auth0|a", harness.account.accountId)
            assertEquals(0, authService.clearLocalSessionCalls.size)
        }

    @Test
    fun `restore without credentials is signed out, with nothing of an earlier account left`() =
        runTest {
            val harness = SessionHarness(FakeAuthenticationService(currentSessionResult = null))
            harness.seedAccountData()

            harness.controller.restore()

            assertEquals(SessionState.SignedOut, harness.controller.state.value)
            harness.assertNoAccountData()
        }

    @Test
    fun `restore with an unusable refresh token is expired`() =
        runTest {
            val authService = FakeAuthenticationService().apply { currentSessionFailure = DomainError.SessionExpired }
            val harness = SessionHarness(authService)
            harness.seedAccountData()

            harness.controller.restore()

            assertEquals(SessionState.Expired, harness.controller.state.value)
            harness.assertNoAccountData()
        }

    @Test
    fun `signing out clears the account's view models, cancels their work and erases its data`() =
        runTest {
            val harness = SessionHarness()
            harness.controller.signedIn(aSessionFor("auth0|a"))
            val account = harness.account
            val probe = account.probe()
            harness.seedAccountData()

            harness.controller.signedOut(account)

            assertEquals(SessionState.SignedOut, harness.controller.state.value)
            assertTrue(probe.cleared)
            assertTrue(probe.job.isCancelled)
            harness.assertNoAccountData()
        }

    @Test
    fun `the same account signing in again gets fresh view models`() =
        runTest {
            val harness = SessionHarness()
            harness.controller.signedIn(aSessionFor("auth0|a"))
            val first = harness.account
            val probe = first.probe()
            harness.controller.signedOut(first)

            harness.controller.signedIn(aSessionFor("auth0|a"))

            assertNotSame(probe, harness.account.probe())
            assertTrue(first.key != harness.account.key)
        }

    @Test
    fun `view models survive while the account stays signed in`() =
        runTest {
            val harness = SessionHarness()
            harness.controller.signedIn(aSessionFor("auth0|a"))
            val probe = harness.account.probe()

            harness.controller.restore()

            assertSame(probe, harness.account.probe())
        }

    @Test
    fun `an expired request ends the session and clears credentials`() =
        runTest {
            val harness = SessionHarness()
            harness.controller.signedIn(aSessionFor("auth0|a"))
            val probe = harness.account.probe()
            harness.seedAccountData()

            harness.controller.sessionExpired(harness.controller.currentSessionToken())

            assertIs<SessionState.Expired>(harness.controller.state.value)
            assertEquals(1, harness.authService.clearLocalSessionCalls.size)
            assertTrue(probe.cleared)
            harness.assertNoAccountData()
        }

    @Test
    fun `several requests failing together end the session once`() =
        runTest {
            val harness = SessionHarness()
            harness.controller.signedIn(aSessionFor("auth0|a"))
            val token = harness.controller.currentSessionToken()
            val erasuresBefore = harness.otherErasures

            repeat(4) { launch { harness.controller.sessionExpired(token) } }
            testScheduler.advanceUntilIdle()

            assertEquals(1, harness.authService.clearLocalSessionCalls.size)
            assertEquals(erasuresBefore + 1, harness.otherErasures)
        }

    @Test
    fun `a late failure from one account does not expire the next`() =
        runTest {
            val harness = SessionHarness()
            harness.controller.signedIn(aSessionFor("auth0|a"))
            val tokenA = harness.controller.currentSessionToken()
            harness.controller.signedOut(harness.account)
            harness.controller.signedIn(aSessionFor("auth0|b"))

            harness.controller.sessionExpired(tokenA)

            assertEquals("auth0|b", harness.account.accountId)
        }

    @Test
    fun `a failure with no session is ignored`() =
        runTest {
            val harness = SessionHarness()

            harness.controller.sessionExpired(harness.controller.currentSessionToken())

            assertEquals(SessionState.Restoring, harness.controller.state.value)
        }

    @Test
    fun `requests failing while the user signs out do not report an expiry`() =
        runTest {
            val harness = SessionHarness()
            harness.controller.signedIn(aSessionFor("auth0|a"))
            val account = harness.account

            harness.controller.signingOut(account)
            harness.controller.sessionExpired(harness.controller.currentSessionToken())

            assertSame(account, harness.account)
        }

    @Test
    fun `expiry is reported again after a sign-out that failed`() =
        runTest {
            val harness = SessionHarness()
            harness.controller.signedIn(aSessionFor("auth0|a"))
            harness.controller.signingOut(harness.account)
            harness.controller.signOutFailed(harness.account)

            harness.controller.sessionExpired(harness.controller.currentSessionToken())

            assertEquals(SessionState.Expired, harness.controller.state.value)
        }

    @Test
    fun `a stale sign-out does not end the next account's session`() =
        runTest {
            val harness = SessionHarness()
            harness.controller.signedIn(aSessionFor("auth0|a"))
            val accountA = harness.account
            harness.controller.signedOut(accountA)
            harness.controller.signedIn(aSessionFor("auth0|b"))

            harness.controller.signedOut(accountA)

            assertEquals("auth0|b", harness.account.accountId)
        }

    @Test
    fun `a link held while signed out opens for the account that signs in`() =
        runTest {
            val harness = SessionHarness(FakeAuthenticationService(currentSessionResult = null))
            harness.pendingLinks.linkReceived(link)
            harness.controller.restore()

            harness.controller.signedIn(aSessionFor("auth0|a"))

            assertEquals(link, harness.pendingLinks.readyLink.value)
        }

    @Test
    fun `a link waiting for one account does not open for the next`() =
        runTest {
            val harness = SessionHarness()
            harness.controller.signedIn(aSessionFor("auth0|a"))
            harness.pendingLinks.linkReceived(link)

            harness.controller.signedOut(harness.account)
            harness.controller.signedIn(aSessionFor("auth0|b"))

            assertNull(harness.pendingLinks.readyLink.value)
        }

    @Test
    fun `releasing view models keeps the session`() =
        runTest {
            val harness = SessionHarness()
            harness.controller.signedIn(aSessionFor("auth0|a"))
            val probe = harness.account.probe()

            harness.controller.releaseViewModels()

            assertTrue(probe.cleared)
            assertEquals("auth0|a", harness.account.accountId)
        }

    @Test
    fun `a failed erasure step stops neither the other steps nor the sign-out`() =
        runTest {
            val harness = SessionHarness()
            harness.controller.signedIn(aSessionFor("auth0|a"))
            harness.seedAccountData()
            harness.tierCache.clearFailure = IOException("disk full")

            harness.controller.signedOut(harness.account)

            assertEquals(SessionState.SignedOut, harness.controller.state.value)
            assertEquals(false, harness.onboarding.complete)
            assertNull(harness.listPreferences.storedZoneId)
            assertNull(harness.mapPreferences.storedZoneId)
            assertTrue(harness.erasureMarker.pending)
        }

    @Test
    fun `nothing signed out shows while the area of the ended account is stored`() =
        runTest {
            val harness = SessionHarness()
            val shownWithArea = mutableListOf<SessionState>()
            backgroundScope.launch(UnconfinedTestDispatcher(testScheduler)) {
                harness.controller.state.collect {
                    val signedOut = it == SessionState.SignedOut || it == SessionState.Expired
                    if (signedOut && harness.areas.current != null) shownWithArea += it
                }
            }

            harness.controller.signedIn(aSessionFor("auth0|a"))
            harness.areas.save(anAnonymousArea())
            harness.controller.signedOut(harness.account)
            harness.controller.signedIn(aSessionFor("auth0|a"))
            harness.areas.save(anAnonymousArea())
            harness.controller.sessionExpired(harness.controller.currentSessionToken())

            assertEquals(emptyList(), shownWithArea)
            assertEquals(SessionState.Expired, harness.controller.state.value)
        }

    @Test
    fun `an erasure that throws still ends the session`() =
        runTest {
            val harness = SessionHarness()
            harness.controller.signedIn(aSessionFor("auth0|a"))
            harness.otherErasureFailure = NoClassDefFoundError("export")

            assertFailsWith<NoClassDefFoundError> { harness.controller.signedOut(harness.account) }

            assertEquals(SessionState.SignedOut, harness.controller.state.value)
        }

    @Test
    fun `a restore that starts during a sign-out changes nothing`() =
        runTest {
            val harness = SessionHarness()
            harness.controller.signedIn(aSessionFor("auth0|a"))
            val erasure = CompletableDeferred<Unit>()
            harness.beforeErasure = { erasure.await() }
            val signOut = launch { harness.controller.signedOut(harness.account) }
            testScheduler.runCurrent()

            val restore = launch { harness.controller.restore() }
            testScheduler.runCurrent()
            val duringErasure = harness.controller.state.value
            // Released before any assert: the sign-out cannot be cancelled, so a failure would hang the test.
            erasure.complete(Unit)
            signOut.join()
            restore.join()

            assertEquals(SessionState.Restoring, duringErasure)
            assertEquals(SessionState.SignedOut, harness.controller.state.value)
        }

    @Test
    fun `a failed erasure escapes neither an expiry nor a restore`() =
        runTest {
            val harness = SessionHarness()
            harness.otherErasureFailure = IllegalStateException("export not deleted")
            harness.erasureMarker.failure = IOException("disk full")
            harness.controller.restore()

            harness.controller.sessionExpired(harness.controller.currentSessionToken())

            assertEquals(SessionState.Expired, harness.controller.state.value)

            val signedOut = SessionHarness(FakeAuthenticationService(currentSessionResult = null))
            signedOut.tierCache.clearFailure = IOException("disk full")

            signedOut.controller.restore()

            assertEquals(SessionState.SignedOut, signedOut.controller.state.value)
        }

    @Test
    fun `a new login erases again, so data a failed erasure left does not reach it`() =
        runTest {
            val harness = SessionHarness()
            harness.controller.signedIn(aSessionFor("auth0|a"))
            harness.seedAccountData()
            harness.tierCache.clearFailure = IOException("disk full")
            harness.controller.signedOut(harness.account)
            harness.tierCache.clearFailure = null

            harness.controller.signedIn(aSessionFor("auth0|b"))

            assertNull(harness.tierCache.stored)
            assertEquals(false, harness.erasureMarker.pending)
        }

    @Test
    fun `restore finishes an erasure the last process did not`() =
        runTest {
            val harness = SessionHarness(FakeAuthenticationService(aSessionFor("auth0|b")))
            harness.seedAccountData()
            harness.erasureMarker.pending = true

            harness.controller.restore()

            harness.assertNoAccountData()
            assertEquals(false, harness.erasureMarker.pending)
        }

    @Test
    fun `an ordinary restore erases nothing`() =
        runTest {
            val harness = SessionHarness(FakeAuthenticationService(aSessionFor("auth0|a")))
            harness.seedAccountData()

            harness.controller.restore()

            assertEquals(SubscriptionTier.PRO, harness.tierCache.stored)
            assertEquals(true, harness.onboarding.complete)
            assertEquals(0, harness.otherErasures)
        }

    @Test
    fun `restore leaves Restoring even when the stored account cannot be read`() =
        runTest {
            val authService =
                FakeAuthenticationService().apply {
                    currentSessionFailure = IllegalStateException("keystore")
                    storedAccountIdFailure = IllegalStateException("keystore")
                }
            val harness = SessionHarness(authService)

            harness.controller.restore()

            assertEquals(SessionState.SignedOut, harness.controller.state.value)
        }
}
