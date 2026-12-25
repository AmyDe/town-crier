package uk.towncrierapp.data.api

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlinx.coroutines.withTimeout
import okhttp3.Call
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Test
import java.io.IOException
import java.net.SocketTimeoutException
import java.util.concurrent.TimeUnit
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertIs

/** Real sockets and real time: the behaviour lives in OkHttp's connection pool. */
class NetworkAwareCallFactoryTest {
    private val server =
        MockWebServer().apply {
            protocols = listOf(Protocol.H2_PRIOR_KNOWLEDGE)
            start()
        }
    private val relay = SilentLinkRelay(server.port)
    private val client =
        OkHttpClient
            .Builder()
            .protocols(listOf(Protocol.H2_PRIOR_KNOWLEDGE))
            .readTimeout(READ_TIMEOUT_MILLIS, TimeUnit.MILLISECONDS)
            .build()

    @AfterEach
    fun tearDown() {
        relay.close()
        server.shutdown()
    }

    @Test
    fun `a plain client reuses a connection that went silent and waits out the read timeout`() {
        server.enqueue(MockResponse().setBody("first"))
        assertEquals("first", client.get())
        relay.goSilent()

        assertFailsWith<SocketTimeoutException> { client.get() }

        assertEquals(1, relay.connections)
    }

    @Test
    fun `after the network is lost, the next request opens a new connection`() {
        val calls = NetworkAwareCallFactory(client)
        server.enqueue(MockResponse().setBody("first"))
        assertEquals("first", calls.get())
        relay.goSilent()

        calls.onDefaultNetworkLost()
        server.enqueue(MockResponse().setBody("second"))

        assertEquals("second", calls.get())
        assertEquals(2, relay.connections)
    }

    @Test
    fun `a request in flight when the network is lost fails at once, and the next one still works`() =
        runTest {
            val calls = NetworkAwareCallFactory(client.newBuilder().readTimeout(30, TimeUnit.SECONDS).build())
            val transport = OkHttpTransport(calls, "test")
            server.enqueue(MockResponse().setBody("first"))
            assertEquals("first", calls.get())
            relay.goSilent()
            val inFlight = async(Dispatchers.IO) { runCatching { transport.execute(request()) } }
            awaitRunningCall()

            calls.onDefaultNetworkLost()

            // Real time: the test clock would expire at once.
            val failure = withContext(Dispatchers.Default) { withTimeout(PROMPT_MILLIS) { inFlight.await() } }
            assertIs<IOException>(failure.exceptionOrNull())
            server.enqueue(MockResponse().setBody("second"))
            assertEquals("second", calls.get())
        }

    @Test
    fun `a change of network leaves a slow request running and gives later ones a new connection`() =
        runTest {
            val calls = NetworkAwareCallFactory(client.newBuilder().readTimeout(30, TimeUnit.SECONDS).build())
            server.enqueue(MockResponse().setBody("slow").setHeadersDelay(500, TimeUnit.MILLISECONDS))
            val inFlight = async(Dispatchers.IO) { calls.get() }
            checkNotNull(server.takeRequest(PROMPT_MILLIS, TimeUnit.MILLISECONDS))

            calls.onDefaultNetworkChanged()
            server.enqueue(MockResponse().setBody("after"))

            assertEquals("after", calls.get())
            assertEquals("slow", inFlight.await())
            assertEquals(2, relay.connections)
        }

    private fun awaitRunningCall() {
        val deadline = System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(PROMPT_MILLIS)
        while (client.dispatcher.runningCallsCount() == 0) {
            check(System.nanoTime() < deadline) { "no call started" }
            Thread.sleep(10)
        }
    }

    private fun request(): Request = Request.Builder().url("http://127.0.0.1:${relay.port}/").build()

    private fun Call.Factory.get(): String = newCall(request()).execute().use { it.body!!.string() }
}

private const val READ_TIMEOUT_MILLIS = 1_000L
private const val PROMPT_MILLIS = 3_000L
