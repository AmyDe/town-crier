package uk.towncrierapp.data.sharing

import kotlinx.coroutines.test.runTest
import okio.Buffer
import org.junit.jupiter.api.Test
import uk.towncrierapp.data.api.AnonymousApiClient
import uk.towncrierapp.data.api.FakeHttpTransport
import uk.towncrierapp.domain.applications.ShareDestination
import java.io.IOException
import kotlin.test.assertEquals
import kotlin.test.assertNull

class ApiShareEventReporterTest {
    private val transport = FakeHttpTransport()
    private val sut = ApiShareEventReporter(AnonymousApiClient("https://api-dev.towncrierapp.uk", transport))

    @Test
    fun `a share is posted as its destination alone, with no Authorization header`() =
        runTest {
            ShareDestination.entries.forEach { _ -> transport.enqueueResponse(204, "") }

            ShareDestination.entries.forEach { sut.report(it) }

            val bodies = transport.requests.map { Buffer().also { buffer -> it.body!!.writeTo(buffer) }.readUtf8() }
            assertEquals(
                listOf("messages", "mail", "whatsapp", "facebook", "copy", "other")
                    .map { """{"destination":"$it"}""" },
                bodies,
            )
            val request = transport.requests.first()
            assertEquals("POST", request.method)
            assertEquals("/v1/share-events", request.url.encodedPath)
            assertNull(request.header("Authorization"))
        }

    @Test
    fun `a failed report is dropped without an error`() =
        runTest {
            transport.enqueueResponse(500, "")
            transport.enqueueFailure(IOException("down"))

            sut.report(ShareDestination.OTHER)
            sut.report(ShareDestination.OTHER)

            assertEquals(2, transport.requests.size)
        }
}
