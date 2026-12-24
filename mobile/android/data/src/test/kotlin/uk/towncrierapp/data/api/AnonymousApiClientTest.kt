package uk.towncrierapp.data.api

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.test.runTest
import okhttp3.Request
import okhttp3.Response
import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.auth.DomainError
import java.io.IOException
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

class AnonymousApiClientTest {
    private val transport = FakeHttpTransport()
    private val sut = AnonymousApiClient("https://api-dev.towncrierapp.uk", transport)

    private suspend fun get() =
        sut.request(ApiEndpoint.get("v1/things", listOf("platform" to "android")), TestResponse.serializer())

    @Test
    fun `a request carries no Authorization header and decodes the body`() =
        runTest {
            transport.enqueueResponse(200, """{"id":"1","name":"one"}""")

            assertEquals(TestResponse("1", "one"), get())

            val request = transport.requests.single()
            assertEquals("GET", request.method)
            assertEquals("/v1/things", request.url.encodedPath)
            assertEquals("android", request.url.queryParameter("platform"))
            assertEquals("application/json", request.header("Accept"))
            assertNull(request.header("Authorization"))
        }

    @Test
    fun `a 401 is a server error, not an expired session, and is not retried`() =
        runTest {
            transport.enqueueResponse(401, "")

            val error = assertFailsWith<DomainError.ServerError> { get() }

            assertEquals(401, error.statusCode)
            assertEquals(1, transport.requests.size)
        }

    @Test
    fun `statuses and error codes map as they do for signed-in requests`() =
        runTest {
            transport.enqueueResponse(404, "")
            transport.enqueueResponse(409, """{"error":"zone_name_taken"}""")

            assertFailsWith<DomainError.NotFound> { get() }
            assertFailsWith<DomainError.WatchZoneNameTaken> { get() }
        }

    @Test
    fun `a transport failure is a network error`() =
        runTest {
            transport.enqueueFailure(IOException("down"))

            assertFailsWith<DomainError.NetworkUnavailable> { get() }
        }

    @Test
    fun `an unreadable body is an unexpected error`() =
        runTest {
            transport.enqueueResponse(200, "<html>")

            assertFailsWith<DomainError.Unexpected> { get() }
        }

    @Test
    fun `a cancelled request stays a cancellation`() =
        runTest {
            val cancelled =
                object : HttpTransport {
                    override suspend fun execute(request: Request): Response = throw CancellationException("cancelled")
                }
            val client = AnonymousApiClient("https://api-dev.towncrierapp.uk", cancelled)

            assertFailsWith<CancellationException> {
                client.request(ApiEndpoint.get("v1/things"), TestResponse.serializer())
            }
        }
}
