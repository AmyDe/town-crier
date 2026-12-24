package uk.towncrierapp.data.api

import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.auth.SessionExpiryReporter
import uk.towncrierapp.domain.auth.anAuthSession
import java.io.IOException
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertIs

class ApiClientTokenRefreshTest {
    private val baseUrl = "https://api-dev.towncrierapp.uk"

    @Test
    fun `on 401, refreshes the session exactly once and retries the request exactly once`() =
        runTest {
            val transport = FakeHttpTransport()
            transport.enqueueResponse(401)
            transport.enqueueResponse(200, """{"id":"1","name":"Test"}""")
            val refreshed = anAuthSession(accessToken = "refreshed-token")
            val authService =
                FakeAuthenticationService(currentSessionResult = anAuthSession(accessToken = "stale-token")).apply {
                    refreshSessionResult = Result.success(refreshed)
                }
            val sut = ApiClient(baseUrl, transport, authService)

            val result = sut.request(ApiEndpoint.get("/applications"), TestResponse.serializer())

            assertEquals(TestResponse("1", "Test"), result)
            assertEquals(1, authService.refreshSessionCalls.size)
            assertEquals(2, transport.requests.size)
            assertEquals("Bearer stale-token", transport.requests[0].header("Authorization"))
            assertEquals("Bearer refreshed-token", transport.requests[1].header("Authorization"))
        }

    @Test
    fun `on 401, when refresh throws IOException, throws NetworkUnavailable`() =
        runTest {
            val transport = FakeHttpTransport()
            transport.enqueueResponse(401)
            val authService =
                FakeAuthenticationService().apply {
                    refreshSessionResult = Result.failure(IOException("no connection"))
                }
            val sut = ApiClient(baseUrl, transport, authService)

            assertIs<DomainError.NetworkUnavailable>(
                assertFailsWith<DomainError> {
                    sut.request(
                        ApiEndpoint.get("/applications"),
                        TestResponse.serializer(),
                    )
                },
            )
        }

    @Test
    fun `on 401, when the refresh token is unusable, throws SessionExpired`() =
        runTest {
            val transport = FakeHttpTransport()
            transport.enqueueResponse(401)
            val authService =
                FakeAuthenticationService().apply {
                    refreshSessionResult = Result.failure(DomainError.SessionExpired)
                }
            val sut = ApiClient(baseUrl, transport, authService)

            assertIs<DomainError.SessionExpired>(
                assertFailsWith<DomainError> {
                    sut.request(
                        ApiEndpoint.get("/applications"),
                        TestResponse.serializer(),
                    )
                },
            )
        }

    @Test
    fun `a 5xx response never triggers a refresh — only 401 does`() =
        runTest {
            val transport = FakeHttpTransport()
            transport.enqueueResponse(500)
            val authService = FakeAuthenticationService()
            val sut = ApiClient(baseUrl, transport, authService)

            assertFailsWith<DomainError.ServerError> {
                sut.request(ApiEndpoint.get("/applications"), TestResponse.serializer())
            }

            assertEquals(0, authService.refreshSessionCalls.size)
            assertEquals(1, transport.requests.size)
        }

    @Test
    fun `on 401, when the refreshed retry also fails over the network, throws NetworkUnavailable`() =
        runTest {
            val transport = FakeHttpTransport()
            transport.enqueueResponse(401)
            transport.enqueueFailure(IOException("dropped"))
            val authService =
                FakeAuthenticationService().apply {
                    refreshSessionResult = Result.success(anAuthSession())
                }
            val sut = ApiClient(baseUrl, transport, authService)

            assertIs<DomainError.NetworkUnavailable>(
                assertFailsWith<DomainError> {
                    sut.request(
                        ApiEndpoint.get("/applications"),
                        TestResponse.serializer(),
                    )
                },
            )
        }

    @Test
    fun `on 401, when the refreshed retry also gets a server error, propagates it rather than looping`() =
        runTest {
            val transport = FakeHttpTransport()
            transport.enqueueResponse(401)
            transport.enqueueResponse(500)
            val authService =
                FakeAuthenticationService().apply {
                    refreshSessionResult = Result.success(anAuthSession())
                }
            val sut = ApiClient(baseUrl, transport, authService)

            assertFailsWith<DomainError.ServerError> {
                sut.request(ApiEndpoint.get("/applications"), TestResponse.serializer())
            }
            assertEquals(1, authService.refreshSessionCalls.size)
        }

    @Test
    fun `a refresh that reports no network is not treated as an expired session`() =
        runTest {
            val transport = FakeHttpTransport()
            transport.enqueueResponse(401)
            val authService =
                FakeAuthenticationService().apply {
                    refreshSessionResult = Result.failure(DomainError.NetworkUnavailable)
                }
            val expiry = FakeSessionExpiryReporter()
            val sut = ApiClient(baseUrl, transport, authService, sessionExpiry = expiry)

            assertFailsWith<DomainError.NetworkUnavailable> { sut.get() }

            assertEquals(emptyList(), expiry.expired)
        }

    @Test
    fun `an unexplained refresh failure does not expire the session`() =
        runTest {
            val transport = FakeHttpTransport()
            transport.enqueueResponse(401)
            val authService =
                FakeAuthenticationService().apply {
                    refreshSessionResult = Result.failure(IllegalStateException("boom"))
                }
            val expiry = FakeSessionExpiryReporter()
            val sut = ApiClient(baseUrl, transport, authService, sessionExpiry = expiry)

            assertFailsWith<DomainError.Unexpected> { sut.get() }

            assertEquals(emptyList(), expiry.expired)
        }

    @Test
    fun `a second 401 reports the session the request started in as expired`() =
        runTest {
            val transport = FakeHttpTransport()
            transport.enqueueResponse(401)
            transport.enqueueResponse(401)
            val expiry = FakeSessionExpiryReporter(token = "account-a")
            val sut = ApiClient(baseUrl, transport, FakeAuthenticationService(), sessionExpiry = expiry)

            assertFailsWith<DomainError.SessionExpired> { sut.get() }

            assertEquals(listOf<Any?>("account-a"), expiry.expired)
        }

    @Test
    fun `a request with no stored credentials reports the session expired`() =
        runTest {
            val expiry = FakeSessionExpiryReporter(token = "account-a")
            val authService = FakeAuthenticationService(currentSessionResult = null)
            val sut = ApiClient(baseUrl, FakeHttpTransport(), authService, sessionExpiry = expiry)

            assertFailsWith<DomainError.SessionExpired> { sut.get() }

            assertEquals(listOf<Any?>("account-a"), expiry.expired)
        }

    @Test
    fun `a byte request reports an expired session too`() =
        runTest {
            val expiry = FakeSessionExpiryReporter(token = "account-a")
            val authService = FakeAuthenticationService(currentSessionResult = null)
            val sut = ApiClient(baseUrl, FakeHttpTransport(), authService, sessionExpiry = expiry)

            assertFailsWith<DomainError.SessionExpired> { sut.requestBytes(ApiEndpoint.get("/me/data")) }

            assertEquals(listOf<Any?>("account-a"), expiry.expired)
        }

    private suspend fun ApiClient.get() = request(ApiEndpoint.get("/applications"), TestResponse.serializer())
}

private class FakeSessionExpiryReporter(
    private val token: Any? = "session",
) : SessionExpiryReporter {
    val expired = mutableListOf<Any?>()

    override fun currentSessionToken(): Any? = token

    override suspend fun sessionExpired(sessionToken: Any?) {
        expired += sessionToken
    }
}
