package uk.towncrierapp.data.watchzones

import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import kotlinx.serialization.json.jsonArray
import kotlinx.serialization.json.jsonObject
import kotlinx.serialization.json.jsonPrimitive
import okio.Buffer
import org.junit.jupiter.api.Test
import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.data.api.FakeHttpTransport
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.watchzones.WorkFilterUpdate
import uk.towncrierapp.domain.watchzones.aWatchZone
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse

class ApiWatchZoneRepositoryWorkTagTest {
    private val transport = FakeHttpTransport()
    private val sut =
        ApiWatchZoneRepository(ApiClient("https://api-dev.towncrierapp.uk", transport, FakeAuthenticationService()))

    private fun sentBody() =
        Json
            .parseToJsonElement(
                Buffer()
                    .also {
                        transport.requests
                            .single()
                            .body
                            ?.writeTo(it)
                    }.readUtf8(),
            ).jsonObject

    private fun keys(name: String) = sentBody().getValue(name).jsonArray.map { it.jsonPrimitive.content }

    @Test
    fun `a listed zone keeps every filter key, known or not`() =
        runTest {
            transport.enqueueResponse(
                200,
                """{"zones":[{"id":"wz-1","name":"Home","latitude":51.5,"longitude":-0.1,"radiusMetres":500,""" +
                    """"workTags":["from_the_future"],"workTagGroups":["builders"]},""" +
                    """{"id":"wz-2","name":"Old","latitude":51.5,"longitude":-0.1,"radiusMetres":500}]}""",
            )

            val (filtered, unfiltered) = sut.zones()

            assertEquals(listOf("from_the_future"), filtered.workTags)
            assertEquals(listOf("builders"), filtered.workTagGroups)
            assertEquals(emptyList(), unfiltered.workTags)
            assertEquals(emptyList(), unfiltered.workTagGroups)
        }

    @Test
    fun `creating without a filter sends neither key`() =
        runTest {
            transport.enqueueResponse(201, "{}")

            sut.create(aWatchZone())

            assertFalse("workTags" in sentBody())
            assertFalse("workTagGroups" in sentBody())
        }

    @Test
    fun `creating with one non-empty list sends both keys`() =
        runTest {
            transport.enqueueResponse(201, "{}")

            sut.create(aWatchZone(workTagGroups = listOf("builders")))

            assertEquals(emptyList(), keys("workTags"))
            assertEquals(listOf("builders"), keys("workTagGroups"))
        }

    @Test
    fun `an update that leaves the filter alone sends neither key, so the server keeps what it has`() =
        runTest {
            transport.enqueueResponse(200, "{}")

            sut.update(aWatchZone(workTags = listOf("tag_a"), workTagGroups = listOf("builders")))

            assertFalse("workTags" in sentBody())
            assertFalse("workTagGroups" in sentBody())
        }

    @Test
    fun `an update that sets the filter sends both keys`() =
        runTest {
            transport.enqueueResponse(200, "{}")

            sut.update(aWatchZone(), WorkFilterUpdate.Set(listOf("tag_a"), emptyList()))

            assertEquals(listOf("tag_a"), keys("workTags"))
            assertEquals(emptyList(), keys("workTagGroups"))
        }

    @Test
    fun `an update that clears the filter sends empty lists`() =
        runTest {
            transport.enqueueResponse(200, "{}")

            sut.update(aWatchZone(), WorkFilterUpdate.Set(emptyList(), emptyList()))

            assertEquals(emptyList(), keys("workTags"))
            assertEquals(emptyList(), keys("workTagGroups"))
        }

    @Test
    fun `a stale filter key is reported as out of date`() =
        runTest {
            transport.enqueueResponse(400, """{"error":"work_tag_invalid"}""")

            assertFailsWith<DomainError.WorkTagsOutOfDate> {
                sut.update(aWatchZone(), WorkFilterUpdate.Set(listOf("gone"), emptyList()))
            }
        }
}
