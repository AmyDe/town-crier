package uk.towncrierapp.data.api

import kotlinx.coroutines.asCoroutineDispatcher
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.withContext
import kotlinx.serialization.KSerializer
import kotlinx.serialization.builtins.serializer
import kotlinx.serialization.encoding.Decoder
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.Response
import okhttp3.ResponseBody.Companion.asResponseBody
import okio.Buffer
import okio.ForwardingSource
import okio.buffer
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.Test
import uk.towncrierapp.data.versionconfig.ApiVersionConfigService
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.auth.SessionExpiryReporter
import java.io.IOException
import java.util.concurrent.Executors
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertTrue

/** Which thread reads bodies, and which one results and session expiry resume on. */
class ApiClientThreadingTest {
    private val ioExecutor = Executors.newSingleThreadExecutor { Thread(it, "test-io") }
    private val callerExecutor = Executors.newSingleThreadExecutor { Thread(it, "test-caller") }
    private val io = ioExecutor.asCoroutineDispatcher()
    private val caller = callerExecutor.asCoroutineDispatcher()
    private val readThreads = mutableListOf<String>()

    @AfterEach
    fun tearDown() {
        ioExecutor.shutdown()
        callerExecutor.shutdown()
    }

    private fun transport(
        code: Int,
        body: String,
    ) = object : HttpTransport {
        override suspend fun execute(request: Request): Response {
            val source =
                object : ForwardingSource(Buffer().writeUtf8(body)) {
                    override fun read(
                        sink: Buffer,
                        byteCount: Long,
                    ): Long {
                        readThreads += Thread.currentThread().name
                        return super.read(sink, byteCount)
                    }
                }
            return Response
                .Builder()
                .request(request)
                .protocol(Protocol.HTTP_1_1)
                .code(code)
                .message("test")
                .body(source.buffer().asResponseBody())
                .build()
        }
    }

    private fun assertAllOn(
        name: String,
        threads: List<String>,
    ) {
        assertTrue(threads.isNotEmpty())
        assertTrue(threads.all { it.startsWith(name) }, "expected $name, was $threads")
    }

    private fun client(
        transport: HttpTransport,
        authService: FakeAuthenticationService = FakeAuthenticationService(),
        sessionExpiry: SessionExpiryReporter = SessionExpiryReporter.None,
    ) = ApiClient("https://api-dev.towncrierapp.uk", transport, authService, sessionExpiry = sessionExpiry, io = io)

    @Test
    fun `a JSON body is read and decoded on the IO dispatcher and returned to the caller's thread`() =
        runTest {
            val decodeThreads = mutableListOf<String>()
            val serializer =
                object : KSerializer<String> by String.serializer() {
                    override fun deserialize(decoder: Decoder): String {
                        decodeThreads += Thread.currentThread().name
                        return decoder.decodeString()
                    }
                }
            val sut = client(transport(200, "\"hello\""))

            withContext(caller) {
                assertEquals("hello", sut.request(ApiEndpoint.get("/v1/things"), serializer))
                assertTrue(Thread.currentThread().name.startsWith("test-caller"))
            }

            assertAllOn("test-io", readThreads)
            assertAllOn("test-io", decodeThreads)
        }

    @Test
    fun `a paged body is read on the IO dispatcher`() =
        runTest {
            val sut = client(transport(200, "\"page\""))

            withContext(caller) { sut.requestPaged(ApiEndpoint.get("/v1/things"), String.serializer()) }

            assertAllOn("test-io", readThreads)
        }

    @Test
    fun `an opaque byte body is read on the IO dispatcher`() =
        runTest {
            val sut = client(transport(200, "bytes"))

            withContext(caller) { sut.requestBytes(ApiEndpoint.get("/v1/me/data")) }

            assertAllOn("test-io", readThreads)
        }

    @Test
    fun `an expired session is reported on the caller's thread`() =
        runTest {
            val reportThreads = mutableListOf<String>()
            val reporter =
                object : SessionExpiryReporter {
                    override fun currentSessionToken(): Any? = null

                    override suspend fun sessionExpired(token: Any?) {
                        reportThreads += Thread.currentThread().name
                    }
                }
            val authService =
                FakeAuthenticationService().apply { refreshSessionResult = Result.success(currentSessionResult!!) }
            val sut = client(transport(401, "{}"), authService, reporter)

            withContext(caller) {
                assertFailsWith<DomainError.SessionExpired> {
                    sut.request(ApiEndpoint.get("/v1/things"), String.serializer())
                }
            }

            assertAllOn("test-caller", reportThreads)
        }

    @Test
    fun `the version config body is read on the IO dispatcher`() =
        runTest {
            val sut =
                ApiVersionConfigService(
                    "https://api-dev.towncrierapp.uk",
                    transport(200, """{"minimumVersion":"1.0.0"}"""),
                    io = io,
                )

            withContext(caller) { sut.fetchMinimumVersion() }

            assertAllOn("test-io", readThreads)
        }

    @Test
    fun `a version config body that fails to arrive is a network failure`() =
        runTest {
            val failing =
                object : HttpTransport {
                    override suspend fun execute(request: Request): Response {
                        val source =
                            object : ForwardingSource(Buffer()) {
                                override fun read(
                                    sink: Buffer,
                                    byteCount: Long,
                                ): Long = throw IOException("reset")
                            }
                        return Response
                            .Builder()
                            .request(request)
                            .protocol(Protocol.HTTP_1_1)
                            .code(200)
                            .message("test")
                            .body(source.buffer().asResponseBody())
                            .build()
                    }
                }
            val sut = ApiVersionConfigService("https://api-dev.towncrierapp.uk", failing)

            assertFailsWith<DomainError.NetworkUnavailable> { sut.fetchMinimumVersion() }
        }
}
