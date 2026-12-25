package uk.towncrierapp.data.auth

import com.auth0.android.authentication.AuthenticationException
import com.auth0.android.result.Credentials
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.async
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import kotlin.test.assertFalse
import kotlin.test.assertSame
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
class Auth0SignInRelayTest {
    private val relay = Auth0SignInRelay()

    private fun aCredentials() = Credentials("id", "access", "Bearer", "refresh", java.util.Date(0), "openid")

    @Test
    fun `a result reaches the sign-in that is waiting for it`() =
        runTest {
            val credentials = aCredentials()
            val waiting = async(start = CoroutineStart.UNDISPATCHED) { relay.signIn {} }
            val restored = async(start = CoroutineStart.UNDISPATCHED) { relay.restored() }

            relay.onSuccess(credentials)
            runCurrent()

            assertTrue(waiting.isCompleted)
            assertSame(credentials, waiting.await())
            assertFalse(restored.isCompleted)
            restored.cancel()
        }

    @Test
    fun `a result for a sign-in whose caller was destroyed is kept for the next one, once`() =
        runTest {
            val credentials = aCredentials()
            val destroyed = async(start = CoroutineStart.UNDISPATCHED) { relay.signIn {} }
            destroyed.cancelAndJoin()

            relay.onSuccess(credentials)
            val restored = async(start = CoroutineStart.UNDISPATCHED) { relay.restored() }
            runCurrent()
            val again = async(start = CoroutineStart.UNDISPATCHED) { relay.restored() }
            runCurrent()

            assertTrue(restored.isCompleted)
            assertSame(credentials, restored.await())
            assertFalse(again.isCompleted)
            again.cancel()
        }

    @Test
    fun `a failure with nobody waiting, as after process death, is kept`() =
        runTest {
            val error = AuthenticationException("a0.authentication_canceled", "closed")

            relay.onFailure(error)
            val restored = async(start = CoroutineStart.UNDISPATCHED) { runCatching { relay.restored() } }
            runCurrent()

            assertTrue(restored.isCompleted)
            assertSame(error, restored.await().exceptionOrNull())
        }

    @Test
    fun `starting a new sign-in drops an unclaimed earlier result`() =
        runTest {
            relay.onSuccess(aCredentials())

            val waiting = async(start = CoroutineStart.UNDISPATCHED) { relay.signIn {} }
            val restored = async(start = CoroutineStart.UNDISPATCHED) { relay.restored() }
            runCurrent()

            assertFalse(waiting.isCompleted)
            assertFalse(restored.isCompleted)
            waiting.cancel()
            restored.cancel()
        }
}
