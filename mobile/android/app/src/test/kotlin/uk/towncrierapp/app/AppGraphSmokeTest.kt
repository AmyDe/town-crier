package uk.towncrierapp.app

import kotlinx.coroutines.test.runTest
import okhttp3.OkHttpClient
import okhttp3.Protocol
import okhttp3.ResponseBody.Companion.toResponseBody
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.io.TempDir
import uk.towncrierapp.data.auth.CredentialsStore
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.anAuthSession
import uk.towncrierapp.presentation.features.settings.exportDirectory
import uk.towncrierapp.presentation.session.SessionState
import java.io.File
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNotNull

/**
 * Android reaches the graph only through [AppPlatform], so a plain JVM test can construct the whole composition
 * root: wiring drift fails here rather than on first launch.
 */
class AppGraphSmokeTest {
    @TempDir
    lateinit var directory: File

    @Test
    fun `constructs the composition root without throwing`() {
        val graph =
            testAppGraph(directory)

        assertEquals("https://api-dev.towncrierapp.uk", graph.baseUrl)
        assertNotNull(graph.authenticationService)
        assertNotNull(graph.userProfileRepository)
        assertNotNull(graph.newAuthCoordinator())
        assertNotNull(graph.sessionController)
        assertNotNull(graph.pendingLinkHolder)
        assertNotNull(graph.applications.repository)
        assertNotNull(graph.saved.repository)
        assertNotNull(graph.watchZones.repository)
        assertNotNull(graph.map.preferencesStore)
        assertNotNull(graph.onboarding.repository)
        assertNotNull(graph.settings.appearanceCoordinator)
        assertNotNull(graph.legal.repository)
        assertNotNull(graph.reviewPrompt.tracker)
        assertNotNull(graph.forceUpdate.versionConfigService)
    }

    @Test
    fun `no device token repository is wired yet`() {
        val graph =
            testAppGraph(directory)

        assertEquals(null, graph.push.deviceTokenRepository)
    }

    @Test
    fun `the version check sends no Authorization header, reads no session and cannot expire one`() =
        runTest {
            val authorization = mutableListOf<String?>()
            var credentialReads = 0
            val countingCredentials =
                object : CredentialsStore by NoOpCredentialsStore {
                    override fun hasValidCredentials(): Boolean {
                        credentialReads++
                        return false
                    }
                }
            val rejecting =
                OkHttpClient
                    .Builder()
                    .addInterceptor { chain ->
                        authorization += chain.request().header("Authorization")
                        okhttp3.Response
                            .Builder()
                            .request(chain.request())
                            .protocol(Protocol.HTTP_1_1)
                            .code(401)
                            .message("Unauthorized")
                            .body("".toResponseBody())
                            .build()
                    }.build()
            val graph = testAppGraph(directory, callFactory = rejecting, credentialsStore = countingCredentials)
            graph.sessionController.signedIn(anAuthSession())
            val signedIn = graph.sessionController.state.value

            assertFailsWith<DomainError.ServerError> {
                graph.forceUpdate.versionConfigService.fetchMinimumVersion()
            }

            assertEquals(listOf<String?>(null), authorization)
            assertEquals(0, credentialReads)
            assertEquals(signedIn, graph.sessionController.state.value)
        }

    @Test
    fun `authAudience defaults to baseUrl when not overridden`() {
        val graph =
            testAppGraph(directory)

        assertEquals("https://api-dev.towncrierapp.uk", graph.authAudience)
    }

    @Test
    fun `authAudience overrides independently of baseUrl for the local-flavor dev-audience case`() {
        val graph =
            testAppGraph(directory, baseUrl = "http://10.0.2.2:8080", authAudience = "https://api-dev.towncrierapp.uk")

        assertEquals("http://10.0.2.2:8080", graph.baseUrl)
        assertEquals("https://api-dev.towncrierapp.uk", graph.authAudience)
    }

    @Test
    fun `a request that finds no credentials ends the session and erases account files`() =
        runTest {
            val graph =
                testAppGraph(directory)
            graph.sessionController.signedIn(anAuthSession())
            val export = File(exportDirectory(directory).apply { mkdirs() }, "town-crier-data.json")
            export.writeText("{}")

            assertFailsWith<DomainError.SessionExpired> { graph.watchZones.repository.zones() }

            assertEquals(SessionState.Expired, graph.sessionController.state.value)
            assertFalse(export.exists())
        }

    @Test
    fun `requests carry the app's version name and code and nothing else in the User-Agent`() =
        runTest {
            val userAgents = mutableListOf<String?>()
            val client =
                OkHttpClient
                    .Builder()
                    .addInterceptor { chain ->
                        userAgents += chain.request().header("User-Agent")
                        okhttp3.Response
                            .Builder()
                            .request(chain.request())
                            .protocol(Protocol.HTTP_1_1)
                            .code(200)
                            .message("OK")
                            .body("""{"minimumVersion":"0.1.0"}""".toResponseBody())
                            .build()
                    }.build()
            val graph =
                testAppGraph(directory, callFactory = client)

            graph.forceUpdate.versionConfigService.fetchMinimumVersion()

            assertEquals(listOf<String?>("TownCrierAndroid/0.1.0 (7)"), userAgents)
        }
}
