package uk.towncrierapp.data.api

import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.currentTime
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.auth.DomainError
import java.io.IOException
import java.net.SocketTimeoutException
import java.net.UnknownHostException
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

@OptIn(ExperimentalCoroutinesApi::class)
class AnonymousApiClientRetryTest {
    private val transport = FakeHttpTransport()
    private val sut = AnonymousApiClient("https://api-dev.towncrierapp.uk", transport)

    private suspend fun get(retries: Boolean = true) =
        sut.request(ApiEndpoint.get("v1/things"), TestResponse.serializer(), retriesOnce = retries)

    private fun enqueueSuccess() = transport.enqueueResponse(200, """{"id":"1","name":"one"}""")

    @Test
    fun `a 503 is tried once more after half a second`() =
        runTest {
            transport.enqueueResponse(503)
            enqueueSuccess()

            assertEquals(TestResponse("1", "one"), get())

            assertEquals(2, transport.requests.size)
            assertEquals(500, currentTime)
        }

    @Test
    fun `a 504 is tried once more`() =
        runTest {
            transport.enqueueResponse(504)
            enqueueSuccess()

            get()

            assertEquals(2, transport.requests.size)
        }

    @Test
    fun `a timeout is tried once more`() =
        runTest {
            transport.enqueueFailure(SocketTimeoutException("slow"))
            enqueueSuccess()

            get()

            assertEquals(2, transport.requests.size)
        }

    @Test
    fun `a second failure is reported and nothing more is sent`() =
        runTest {
            transport.enqueueResponse(503)
            transport.enqueueResponse(504)
            enqueueSuccess()

            assertEquals(504, assertFailsWith<DomainError.ServerError> { get() }.status)
            assertEquals(2, transport.requests.size)
        }

    @Test
    fun `a second timeout is a network error`() =
        runTest {
            transport.enqueueFailure(SocketTimeoutException("slow"))
            transport.enqueueFailure(SocketTimeoutException("slow"))

            assertFailsWith<DomainError.NetworkUnavailable> { get() }
            assertEquals(2, transport.requests.size)
        }

    @Test
    fun `being offline is not retried`() =
        runTest {
            transport.enqueueFailure(UnknownHostException("offline"))
            enqueueSuccess()

            assertFailsWith<DomainError.NetworkUnavailable> { get() }
            assertEquals(1, transport.requests.size)
        }

    @Test
    fun `other statuses, 429 among them, are not retried`() =
        runTest {
            listOf(429, 500, 502).forEach { status ->
                transport.enqueueResponse(status)

                assertEquals(status, assertFailsWith<DomainError.ServerError> { get() }.status)
            }
            assertEquals(3, transport.requests.size)
        }

    @Test
    fun `a body that cannot be decoded is not retried`() =
        runTest {
            transport.enqueueResponse(200, "<html>")
            enqueueSuccess()

            assertFailsWith<DomainError.Unexpected> { get() }
            assertEquals(1, transport.requests.size)
        }

    @Test
    fun `nothing is retried unless the call asks for it`() =
        runTest {
            transport.enqueueResponse(503)
            transport.enqueueFailure(SocketTimeoutException("slow"))
            transport.enqueueFailure(IOException("down"))

            assertFailsWith<DomainError.ServerError> { get(retries = false) }
            assertFailsWith<DomainError.NetworkUnavailable> { get(retries = false) }
            assertEquals(2, transport.requests.size)
        }
}
