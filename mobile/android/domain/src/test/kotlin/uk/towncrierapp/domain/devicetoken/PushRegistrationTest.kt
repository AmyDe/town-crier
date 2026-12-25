package uk.towncrierapp.domain.devicetoken

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.auth.DomainError
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

class PushRegistrationTest {
    private val tokens = FakePushTokenSource()
    private val repository = FakeDeviceTokenRepository()
    private var session: Any? = Any()
    private val sut = PushRegistration(tokens, repository) { session }

    @Test
    fun `registers the current token when there is a session`() =
        runTest {
            sut.register()

            assertEquals(listOf("token-1"), repository.registerCalls)
        }

    @Test
    fun `asks for no token and sends nothing without a session`() =
        runTest {
            session = null

            sut.register()

            assertEquals(0, tokens.currentTokenCalls.size)
            assertEquals(emptyList(), repository.registerCalls)
        }

    @Test
    fun `sends nothing where push is not available`() =
        runTest {
            tokens.token = null

            sut.register()

            assertEquals(emptyList(), repository.registerCalls)
        }

    @Test
    fun `registers again for a second account in the same process`() =
        runTest {
            sut.register()
            session = Any()

            sut.register()

            assertEquals(listOf("token-1", "token-1"), repository.registerCalls)
        }

    @Test
    fun `tries a failed registration again on return to the app`() =
        runTest {
            repository.registerResult = Result.failure(DomainError.NetworkUnavailable)
            sut.register()
            repository.registerResult = Result.success(Unit)

            sut.retryIfFailed()

            assertEquals(listOf("token-1", "token-1"), repository.registerCalls)
        }

    @Test
    fun `sends nothing on return to the app after a success`() =
        runTest {
            sut.register()

            sut.retryIfFailed()

            assertEquals(listOf("token-1"), repository.registerCalls)
        }

    @Test
    fun `tries again on return to the app when there was no token`() =
        runTest {
            tokens.token = null
            sut.register()
            tokens.token = "token-2"

            sut.retryIfFailed()

            assertEquals(listOf("token-2"), repository.registerCalls)
        }

    @Test
    fun `has one request in flight, and a rotation during it sends the newer token next`() =
        runTest {
            val answer = CompletableDeferred<Unit>()
            repository.beforeAnswer = { answer.await() }
            launch { sut.register() }
            runCurrent()
            tokens.token = "token-2"
            launch { sut.register() }
            runCurrent()
            assertEquals(listOf("token-1"), repository.registerCalls)

            answer.complete(Unit)
            runCurrent()

            assertEquals(listOf("token-1", "token-2"), repository.registerCalls)
        }

    @Test
    fun `sign-out removes a token this process never registered, then deletes it on the device`() =
        runTest {
            sut.removeForSignOut()

            assertEquals(listOf("token-1"), repository.removeCalls)
            assertEquals(1, tokens.deleteTokenCalls.size)
        }

    @Test
    fun `a removal the server refuses still deletes the token on the device and reports the failure`() =
        runTest {
            repository.removeResult = Result.failure(DomainError.NetworkUnavailable)

            assertFailsWith<DomainError.NetworkUnavailable> { sut.removeForSignOut() }

            assertEquals(1, tokens.deleteTokenCalls.size)
        }

    @Test
    fun `a removal that hangs does not hold sign-out for longer than the limit`() =
        runTest {
            repository.beforeAnswer = { awaitCancellation() }

            sut.removeForSignOut()

            assertEquals(5_000, testScheduler.currentTime)
            assertEquals(1, tokens.deleteTokenCalls.size)
        }

    @Test
    fun `removal waits for a registration in flight, so the registration cannot land after it`() =
        runTest {
            val answer = CompletableDeferred<Unit>()
            repository.beforeAnswer = { answer.await() }
            launch { sut.register() }
            runCurrent()
            launch { sut.removeForSignOut() }
            runCurrent()
            assertEquals(emptyList(), repository.removeCalls)

            answer.complete(Unit)
            runCurrent()

            assertEquals(listOf("token-1"), repository.removeCalls)
        }

    @Test
    fun `nothing registers the leaving account again while it signs out`() =
        runTest {
            sut.removeForSignOut()

            sut.register()
            sut.retryIfFailed()

            assertEquals(emptyList(), repository.registerCalls)
        }

    @Test
    fun `a sign-out that fails registers the account again`() =
        runTest {
            sut.removeForSignOut()

            sut.signOutFailed()

            assertEquals(listOf("token-1"), repository.registerCalls)
        }

    @Test
    fun `an expired session deletes the token on the device without a request`() =
        runTest {
            session = null

            sut.discard()

            assertEquals(1, tokens.deleteTokenCalls.size)
            assertEquals(emptyList(), repository.removeCalls)
        }
}
