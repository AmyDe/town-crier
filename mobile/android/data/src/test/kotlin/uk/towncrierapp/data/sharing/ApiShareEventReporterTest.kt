package uk.towncrierapp.data.sharing

import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.awaitCancellation
import kotlinx.coroutines.cancelAndJoin
import kotlinx.coroutines.launch
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import okhttp3.Request
import okhttp3.Response
import okio.Buffer
import org.junit.jupiter.api.Test
import uk.towncrierapp.data.api.AnonymousApiClient
import uk.towncrierapp.data.api.FakeHttpTransport
import uk.towncrierapp.data.api.HttpTransport
import uk.towncrierapp.domain.applications.ShareDestination
import java.io.IOException
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ApiShareEventReporterTest {
    private val transport = FakeHttpTransport()

    // The client hops to the test dispatcher, so that virtual time cannot pass the limit while it works.
    private fun TestScope.reporter() =
        ApiShareEventReporter(
            AnonymousApiClient(
                "https://api-dev.towncrierapp.uk",
                transport,
                io = StandardTestDispatcher(testScheduler),
            ),
        )

    @Test
    fun `a share is posted as its destination alone, with no Authorization header`() =
        runTest {
            val sut = reporter()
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
            val sut = reporter()
            transport.enqueueResponse(500, "")
            transport.enqueueFailure(IOException("down"))

            sut.report(ShareDestination.OTHER)
            sut.report(ShareDestination.OTHER)

            assertEquals(2, transport.requests.size)
        }

    @Test
    fun `a stalled report is given up after five seconds without an error`() =
        runTest {
            val sut = ApiShareEventReporter(stalledClient(StandardTestDispatcher(testScheduler)))

            sut.report(ShareDestination.OTHER)

            assertEquals(5_000, testScheduler.currentTime)
        }

    @Test
    fun `cancelling a report from outside still cancels it`() =
        runTest {
            val sut = ApiShareEventReporter(stalledClient(StandardTestDispatcher(testScheduler)))
            var returned = false
            val report =
                launch {
                    sut.report(ShareDestination.OTHER)
                    returned = true
                }
            runCurrent()

            report.cancelAndJoin()

            assertTrue(report.isCancelled)
            assertFalse(returned)
        }

    private fun stalledClient(io: CoroutineDispatcher) =
        AnonymousApiClient(
            "https://api-dev.towncrierapp.uk",
            object : HttpTransport {
                override suspend fun execute(request: Request): Response = awaitCancellation()
            },
            io = io,
        )
}
