package uk.towncrierapp.data.anonymous

import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import uk.towncrierapp.data.api.AnonymousApiClient
import uk.towncrierapp.data.api.FakeHttpTransport
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.watchzones.Coordinate
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertNull

private const val ROW =
    """{"name":"24/00123/FUL","uid":"u1","areaName":"Croydon","areaId":301,"address":"1 Example Street",
    "description":"Loft","appState":"Permitted","startDate":"2026-01-15","latitude":52.206,"longitude":0.122,
    "url":"https://planning.example.org/1","lastDifferent":"2026-03-13T09:30:00+00:00","authoritySlug":"croydon"}"""

private val centre = Coordinate(52.2, 0.12)

class ApiAnonymousApplicationsRepositoryTest {
    private val transport = FakeHttpTransport()
    private val sut =
        ApiAnonymousApplicationsRepository(AnonymousApiClient("https://api-dev.towncrierapp.uk", transport))

    @Test
    fun `nearby asks for one page of 200, newest first, with no Authorization header`() =
        runTest {
            transport.enqueueResponse(200, "[$ROW]")

            val applications = sut.nearby(centre, 1_500.0)

            val url = transport.requests.single().url
            assertEquals("/v1/applications/near-point", url.encodedPath)
            assertEquals("52.2", url.queryParameter("lat"))
            assertEquals("0.12", url.queryParameter("lng"))
            assertEquals("1500.0", url.queryParameter("radius"))
            assertEquals("200", url.queryParameter("limit"))
            assertEquals("recent", url.queryParameter("sort"))
            assertNull(transport.requests.single().header("Authorization"))
            val application = applications.single()
            assertEquals(PlanningApplicationId("301", "24/00123/FUL"), application.id)
            assertEquals("croydon", application.authority.slug)
            assertEquals(ApplicationStatus.Permitted, application.status)
            assertEquals("https://planning.example.org/1", application.portalUrl)
        }

    @Test
    fun `nearby retries a 503 once`() =
        runTest {
            transport.enqueueResponse(503)
            transport.enqueueResponse(200, "[]")

            assertEquals(emptyList(), sut.nearby(centre, 1_500.0))
            assertEquals(2, transport.requests.size)
        }

    @Test
    fun `clusters send the circle, the box and the zoom, and carry each member's slug`() =
        runTest {
            transport.enqueueResponse(
                200,
                """[{"latitude":52.206,"longitude":0.122,"count":1,"statusCounts":{"Permitted":1},
                "applicationId":{"authority":"301","name":"24/1","authoritySlug":"croydon"}},
                {"latitude":52.207,"longitude":0.123,"count":2,"statusCounts":{"Undecided":2},"applicationId":null,
                "applicationIds":[{"authority":"301","name":"24/2","authoritySlug":"croydon"},
                {"authority":"302","name":"24/3","authoritySlug":""}]}]""",
            )

            val cells = sut.clusters(centre, 500.0, MapViewport(0.1, 52.1, 0.2, 52.3), zoom = 14)

            val url = transport.requests.single().url
            assertEquals("/v1/applications/clusters", url.encodedPath)
            assertEquals("500.0", url.queryParameter("radius"))
            assertEquals("0.1,52.1,0.2,52.3", url.queryParameter("bbox"))
            assertEquals("14", url.queryParameter("zoom"))
            assertEquals(mapOf(PlanningApplicationId("301", "24/1") to "croydon"), cells[0].slugs)
            assertEquals(mapOf(PlanningApplicationId("301", "24/2") to "croydon"), cells[1].slugs)
            assertEquals(2, cells[1].cluster.members.size)
        }

    @Test
    fun `clusters are not retried`() =
        runTest {
            transport.enqueueResponse(503)

            assertFailsWith<DomainError.ServerError> {
                sut.clusters(centre, 500.0, MapViewport(0.1, 52.1, 0.2, 52.3), zoom = 14)
            }
            assertEquals(1, transport.requests.size)
        }

    @Test
    fun `by slug keeps the slashes of the reference and escapes its percent signs`() =
        runTest {
            transport.enqueueResponse(200, ROW)

            sut.bySlug("croydon", "24/00%1/FUL")

            assertEquals(
                "/v1/applications/by-slug/croydon/24/00%251/FUL",
                transport.requests
                    .single()
                    .url.encodedPath,
            )
        }

    @Test
    fun `by slug sends the link code it was opened with, and none otherwise`() =
        runTest {
            transport.enqueueResponse(200, ROW)
            transport.enqueueResponse(200, ROW)

            sut.bySlug("croydon", "24/1", linkCode = "aB3xY9")
            sut.bySlug("croydon", "24/1")

            assertEquals(listOf("aB3xY9", null), transport.requests.map { it.url.queryParameter("s") })
        }

    @Test
    fun `by slug does not retry, and a 404 is not found`() =
        runTest {
            transport.enqueueResponse(404)

            assertFailsWith<DomainError.NotFound> { sut.bySlug("croydon", "24/1") }
            assertEquals(1, transport.requests.size)
        }
}
