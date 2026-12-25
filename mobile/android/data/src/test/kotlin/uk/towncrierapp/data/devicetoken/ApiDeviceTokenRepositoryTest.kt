package uk.towncrierapp.data.devicetoken

import kotlinx.coroutines.test.runTest
import okhttp3.Request
import okio.Buffer
import org.junit.jupiter.api.Test
import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.data.api.FakeHttpTransport
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import kotlin.test.assertEquals

class ApiDeviceTokenRepositoryTest {
    private val transport = FakeHttpTransport()
    private val sut =
        ApiDeviceTokenRepository(
            ApiClient("https://api-dev.towncrierapp.uk", transport, FakeAuthenticationService()),
        )

    private fun Request.bodyText(): String = Buffer().also { body?.writeTo(it) }.readUtf8()

    @Test
    fun `registering puts the token and the Android platform in the body`() =
        runTest {
            transport.enqueueResponse(204)

            sut.register("fcm:token/1")

            val request = transport.requests.single()
            assertEquals("PUT", request.method)
            assertEquals("/v1/me/device-token", request.url.encodedPath)
            assertEquals("""{"token":"fcm:token/1","platform":"Android"}""", request.bodyText())
        }

    @Test
    fun `removing sends the token in the body of the delete, never in the URL`() =
        runTest {
            transport.enqueueResponse(204)

            sut.remove("fcm:token/1")

            val request = transport.requests.single()
            assertEquals("DELETE", request.method)
            assertEquals("https://api-dev.towncrierapp.uk/v1/me/device-token", request.url.toString())
            assertEquals("""{"token":"fcm:token/1"}""", request.bodyText())
        }
}
