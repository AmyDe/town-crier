package uk.towncrierapp.data.watchzones

import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.data.api.FakeHttpTransport
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.watchzones.aWorkTagCatalog
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

class ApiWorkTagCatalogRepositoryTest {
    private val body =
        """{"version":1,"tags":[{"key":"tag_a","label":"Alpha works"},{"key":"tag_b","label":"Bravo works"},""" +
            """{"key":"tag_c","label":"Charlie works"},{"key":"tag_d","label":"Delta works"}],""" +
            """"groups":[{"key":"group_one","label":"Group One","tags":["tag_a","tag_b"]},""" +
            """{"key":"group_two","label":"Group Two","tags":["tag_b","tag_c"]}]}"""

    private val transport = FakeHttpTransport()
    private val sut =
        ApiWorkTagCatalogRepository(
            ApiClient("https://api-dev.towncrierapp.uk", transport, FakeAuthenticationService()),
        )

    @Test
    fun `loads the catalog from the work tags route`() =
        runTest {
            transport.enqueueResponse(200, body)

            assertEquals(aWorkTagCatalog(), sut.catalog())
            assertEquals("GET", transport.requests.single().method)
            assertEquals(
                "/v1/work-tags",
                transport.requests
                    .single()
                    .url.encodedPath,
            )
        }

    @Test
    fun `a second load makes no second request`() =
        runTest {
            transport.enqueueResponse(200, body)

            sut.catalog()
            sut.catalog()

            assertEquals(1, transport.requests.size)
        }

    @Test
    fun `bypassing the cache fetches again and keeps the new catalog`() =
        runTest {
            transport.enqueueResponse(200, body)
            transport.enqueueResponse(200, body.replace("\"version\":1", "\"version\":2"))
            sut.catalog()

            assertEquals(2, sut.catalog(bypassCache = true).version)
            assertEquals(2, sut.catalog().version)
            assertEquals(2, transport.requests.size)
        }

    @Test
    fun `a failed load is not cached`() =
        runTest {
            transport.enqueueResponse(500)
            transport.enqueueResponse(200, body)

            assertFailsWith<DomainError.ServerError> { sut.catalog() }

            assertEquals(1, sut.catalog().version)
        }
}
