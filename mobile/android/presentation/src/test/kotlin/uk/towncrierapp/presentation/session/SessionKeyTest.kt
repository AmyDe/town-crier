package uk.towncrierapp.presentation.session

import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.aUserProfile
import uk.towncrierapp.domain.auth.anAuthSession
import uk.towncrierapp.presentation.MainDispatcherExtension
import java.io.IOException
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotEquals
import kotlin.test.assertNull

/** The key that saved UI state hangs on, across sign-ins and processes. */
@ExtendWith(MainDispatcherExtension::class)
class SessionKeyTest {
    private val session = anAuthSession(userProfile = aUserProfile(userId = "auth0|a"))
    private val harness = SessionHarness()

    private suspend fun SessionController.restoredKey(): String {
        restore()
        return (state.value as SessionState.SignedIn).account.key
    }

    @Test
    fun `a restored session has the key of its sign-in, which names no account`() =
        runTest {
            harness.erasureMarker.pending = true
            harness.controller.signedIn(session)
            val key = harness.account.key

            assertEquals(key, harness.nextProcess().restoredKey())
            assertFalse("auth0" in key)
        }

    @Test
    fun `the same account signing in again gets a new key, before and after a restart`() =
        runTest {
            harness.controller.signedIn(session)
            val first = harness.account.key
            harness.controller.signedOut(harness.account)

            harness.controller.signedIn(session)

            assertNotEquals(first, harness.account.key)
            assertEquals(harness.account.key, harness.nextProcess().restoredKey())
        }

    @Test
    fun `the key is stored for the session and erased when it ends`() =
        runTest {
            harness.controller.signedIn(session)
            assertEquals(harness.account.key, harness.sessionKeys.stored)

            harness.controller.signedOut(harness.account)

            assertNull(harness.sessionKeys.stored)
        }

    @Test
    fun `with no stored key a restore uses the account id`() =
        runTest {
            val signedInBeforeTheUpdate = SessionHarness()

            assertEquals(
                signedInBeforeTheUpdate.authService.currentSessionResult
                    ?.userProfile
                    ?.userId,
                signedInBeforeTheUpdate.controller.restoredKey(),
            )
        }

    @Test
    fun `a key that cannot be written does not block the sign-in`() =
        runTest {
            harness.sessionKeys.writeFailure = IOException("disk full")

            harness.controller.signedIn(session)

            assertEquals("auth0|a", harness.account.accountId)
        }
}
