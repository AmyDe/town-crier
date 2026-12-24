package uk.towncrierapp.data.api

import kotlinx.coroutines.test.runTest
import okhttp3.Interceptor
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.jupiter.api.Test
import kotlin.test.assertEquals

class OkHttpTransportTest {
    private val sent = mutableListOf<Request>()
    private val capture =
        Interceptor { chain ->
            sent += chain.request()
            Response
                .Builder()
                .request(chain.request())
                .protocol(Protocol.HTTP_1_1)
                .code(200)
                .message("OK")
                .body("{}".toResponseBody())
                .build()
        }

    @Test
    fun `every request names the app and its version, replacing OkHttp's own User-Agent`() =
        runTest {
            val sut =
                OkHttpTransport(
                    OkHttpClient.Builder().addInterceptor(capture).build(),
                    userAgent = "TownCrierAndroid/1.2.3 (45)",
                )

            sut.execute(Request.Builder().url("https://api-dev.towncrierapp.uk/v1/me").build())
            sut.execute(
                Request
                    .Builder()
                    .url("https://api-dev.towncrierapp.uk/v1/version-config")
                    .header("User-Agent", "something-else")
                    .build(),
            )

            assertEquals(
                listOf("TownCrierAndroid/1.2.3 (45)", "TownCrierAndroid/1.2.3 (45)"),
                sent.map { it.header("User-Agent") },
            )
        }

    @Test
    fun `the API's HTTP client allows 30 seconds for a read`() {
        assertEquals(30_000, townCrierCallFactory().readTimeoutMillis)
    }
}
