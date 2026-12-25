package uk.towncrierapp.app

import com.auth0.android.result.Credentials
import kotlinx.coroutines.flow.flowOf
import kotlinx.coroutines.test.runTest
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import okio.Buffer
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.io.TempDir
import uk.towncrierapp.data.auth.CredentialsStore
import uk.towncrierapp.domain.auth.anAuthSession
import uk.towncrierapp.domain.devicetoken.FakePushTokenSource
import uk.towncrierapp.presentation.session.AccountScope
import uk.towncrierapp.presentation.session.SessionState
import java.io.File
import java.util.Base64
import kotlin.test.assertEquals

class PushGraphTest {
    @TempDir
    lateinit var directory: File

    private val tokens = FakePushTokenSource()
    private val requests = mutableListOf<String>()
    private var clearedNotifications = 0

    private val server =
        OkHttpClient
            .Builder()
            .addInterceptor { chain ->
                val request = chain.request()
                val body = Buffer().also { request.body?.writeTo(it) }.readUtf8()
                requests += "${request.method} ${request.url.encodedPath} $body"
                Response
                    .Builder()
                    .request(request)
                    .protocol(Protocol.HTTP_1_1)
                    .code(204)
                    .message("No Content")
                    .body("".toResponseBody())
                    .build()
            }.build()

    private fun graph(credentials: CredentialsStore = NoOpCredentialsStore) =
        testAppGraph(
            directory,
            callFactory = server,
            credentialsStore = credentials,
            push = PushPlatform(tokens, isAvailable = true, clearNotifications = { clearedNotifications++ }),
        )

    private object SignedInCredentials : CredentialsStore by NoOpCredentialsStore {
        override fun hasValidCredentials(): Boolean = true

        override suspend fun credentials(): Credentials {
            val claims = Base64.getUrlEncoder().encodeToString("""{"sub":"user"}""".toByteArray())
            return Credentials("header.$claims.signature", "access", "Bearer", "refresh", java.util.Date(0), "openid")
        }
    }

    @Test
    fun `a session that starts registers this device`() =
        runTest {
            val graph = graph(SignedInCredentials)
            graph.sessionController.signedIn(anAuthSession())

            graph.push.follow(flowOf(graph.sessionController.state.value))

            assertEquals(listOf("""PUT /v1/me/device-token {"token":"token-1","platform":"Android"}"""), requests)
        }

    @Test
    fun `an expired session drops the token on the device and sends nothing`() =
        runTest {
            val graph = graph()

            graph.push.follow(flowOf(SessionState.Expired))

            assertEquals(1, tokens.deleteTokenCalls.size)
            assertEquals(emptyList(), requests)
        }

    @Test
    fun `signed out and restoring touch no token`() =
        runTest {
            val graph = graph()

            graph.push.follow(flowOf(SessionState.Restoring, SessionState.SignedOut))

            assertEquals(0, tokens.currentTokenCalls.size + tokens.deleteTokenCalls.size)
        }

    @Test
    fun `a signed-in state with no current session asks for no token`() =
        runTest {
            val graph = graph()

            graph.push.follow(flowOf(SessionState.SignedIn(AccountScope("user", "key"))))

            assertEquals(0, tokens.currentTokenCalls.size)
        }

    @Test
    fun `an account boundary clears the notifications of the account that left`() =
        runTest {
            val graph = graph()

            graph.sessionController.signedIn(anAuthSession())

            assertEquals(1, clearedNotifications)
        }
}
