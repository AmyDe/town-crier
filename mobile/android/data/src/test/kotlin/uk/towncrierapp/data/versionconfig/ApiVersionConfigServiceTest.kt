package uk.towncrierapp.data.versionconfig

import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import uk.towncrierapp.data.api.AnonymousApiClient
import uk.towncrierapp.data.api.FakeHttpTransport
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.versionconfig.AppVersion
import java.io.IOException
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertIs
import kotlin.test.assertNull

class ApiVersionConfigServiceTest {
    private val baseUrl = "https://api-dev.towncrierapp.uk"

    @Test
    fun `fetchMinimumVersion GETs v1 version-config for android with no Authorization header`() =
        runTest {
            val transport = FakeHttpTransport()
            transport.enqueueResponse(200, """{"minimumVersion":"1.2.0"}""")
            val sut = ApiVersionConfigService(AnonymousApiClient(baseUrl, transport))

            val version = sut.fetchMinimumVersion()

            assertEquals(AppVersion(1, 2, 0), version)
            val request = transport.requests.single()
            assertEquals("GET", request.method)
            assertEquals("/v1/version-config", request.url.encodedPath)
            assertEquals("android", request.url.queryParameter("platform"))
            assertNull(request.header("Authorization"))
        }

    @Test
    fun `a transport failure maps to NetworkUnavailable`() =
        runTest {
            val transport = FakeHttpTransport()
            transport.enqueueFailure(IOException("down"))
            val sut = ApiVersionConfigService(AnonymousApiClient(baseUrl, transport))

            assertIs<DomainError.NetworkUnavailable>(assertFailsWith<DomainError> { sut.fetchMinimumVersion() })
        }

    @Test
    fun `a non-2xx response maps to a DomainError rather than throwing raw`() =
        runTest {
            val transport = FakeHttpTransport()
            transport.enqueueResponse(500, "boom")
            val sut = ApiVersionConfigService(AnonymousApiClient(baseUrl, transport))

            assertFailsWith<DomainError> { sut.fetchMinimumVersion() }
        }
}
