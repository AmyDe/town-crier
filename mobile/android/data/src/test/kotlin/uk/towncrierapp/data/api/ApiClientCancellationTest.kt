package uk.towncrierapp.data.api

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.test.runTest
import okhttp3.Request
import okhttp3.Response
import org.junit.jupiter.api.Test
import uk.towncrierapp.data.versionconfig.ApiVersionConfigService
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.auth.SessionExpiryReporter
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

/** A cancelled request stays a cancellation: not a network failure, and not an expired session. */
class ApiClientCancellationTest {
    private val cancelled =
        object : HttpTransport {
            override suspend fun execute(request: Request): Response = throw CancellationException("cancelled")
        }

    private var expiries = 0

    private val reporter =
        object : SessionExpiryReporter {
            override fun currentSessionToken(): Any? = null

            override suspend fun sessionExpired(token: Any?) {
                expiries++
            }
        }

    private fun client(
        transport: HttpTransport,
        authService: FakeAuthenticationService = FakeAuthenticationService(),
    ) = ApiClient("https://api-dev.towncrierapp.uk", transport, authService, sessionExpiry = reporter)

    @Test
    fun `a cancelled request is rethrown`() =
        runTest {
            val sut = client(cancelled)

            assertFailsWith<CancellationException> { sut.request(ApiEndpoint.get("/v1/me"), TestResponse.serializer()) }
            assertFailsWith<CancellationException> { sut.requestBytes(ApiEndpoint.get("/v1/me/data")) }
        }

    @Test
    fun `a cancelled token refresh after a 401 does not expire the session`() =
        runTest {
            val transport = FakeHttpTransport()
            transport.enqueueResponse(401, "")
            val authService = FakeAuthenticationService().apply { currentSessionFailure = null }
            authService.refreshSessionResult = Result.failure(CancellationException("cancelled"))
            val sut = client(transport, authService)

            assertFailsWith<CancellationException> { sut.requestBytes(ApiEndpoint.get("/v1/me/data")) }
            assertEquals(0, expiries)
        }

    @Test
    fun `a cancelled version check is rethrown`() =
        runTest {
            val sut = ApiVersionConfigService(AnonymousApiClient("https://api-dev.towncrierapp.uk", cancelled))

            assertFailsWith<CancellationException> { sut.fetchMinimumVersion() }
        }
}
