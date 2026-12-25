package uk.towncrierapp.data.anonymous

import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import uk.towncrierapp.data.api.FakeHttpTransport
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.Coordinate
import java.io.IOException
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

class PostcodesIoGeocoderTest {
    private val transport = FakeHttpTransport()
    private val sut = PostcodesIoGeocoder(transport)

    @Test
    fun `asks postcodes io directly, with no Authorization header`() =
        runTest {
            transport.enqueueResponse(200, """{"status":200,"result":{"latitude":52.2,"longitude":0.12,"x":1}}""")

            assertEquals(Coordinate(52.2, 0.12), sut.geocode("CB1 2AD"))

            val request = transport.requests.single()
            assertEquals("api.postcodes.io", request.url.host)
            assertEquals("/postcodes/CB1%202AD", request.url.encodedPath)
            assertEquals("application/json", request.header("Accept"))
            assertNull(request.header("Authorization"))
        }

    @Test
    fun `an unknown postcode, a server failure and an unreadable body all fail the lookup`() =
        runTest {
            transport.enqueueResponse(404, """{"status":404,"error":"Postcode not found"}""")
            transport.enqueueResponse(500)
            transport.enqueueResponse(200, """{"status":200,"result":null}""")

            repeat(3) { assertFailsWith<DomainError.GeocodingFailed> { sut.geocode("ZZ1 1ZZ") } }
            assertEquals(3, transport.requests.size)
        }

    @Test
    fun `a transport failure is a network error`() =
        runTest {
            transport.enqueueFailure(IOException("down"))

            assertFailsWith<DomainError.NetworkUnavailable> { sut.geocode("CB1 2AD") }
        }
}
