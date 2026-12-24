package uk.towncrierapp.app

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import okhttp3.Protocol
import okhttp3.Request
import okhttp3.Response
import okhttp3.ResponseBody.Companion.toResponseBody
import okio.Buffer
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.BeforeEach
import org.junit.jupiter.api.Test
import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.data.api.HttpTransport
import uk.towncrierapp.data.watchzones.ApiWatchZoneRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.FakePostcodeGeocoder
import uk.towncrierapp.domain.watchzones.FakeWorkTagCatalogRepository
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.presentation.features.watchzones.WatchZoneEditorViewModel
import uk.towncrierapp.presentation.session.AccountEntities
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

/** From the zone list's row, through the id-only route and the editor, to the bytes sent back. */
class ZoneEditRouteTest {
    private val boundary =
        """{"type":"Polygon","coordinates":[[[0.11,52.2],[0.13,52.2],[0.135,52.21],[0.12,52.205],[0.11,52.2]]]}"""

    private val listBody =
        """{"zones":[{"id":"wz-1","name":"Field","latitude":52.2041,"longitude":0.1212,"radiusMetres":900.5,""" +
            """"authorityId":27,"pushEnabled":false,"emailInstantEnabled":false,"boundary":$boundary,""" +
            """"workTags":["from_the_future"],"workTagGroups":["builders"]}]}"""

    private val patches = mutableListOf<String>()

    private val transport =
        object : HttpTransport {
            override suspend fun execute(request: Request): Response {
                if (request.method == "PATCH") {
                    patches += Buffer().also { request.body?.writeTo(it) }.readUtf8()
                }
                return Response
                    .Builder()
                    .request(request)
                    .protocol(Protocol.HTTP_1_1)
                    .code(200)
                    .message("OK")
                    .body((if (request.method == "GET") listBody else "{}").toResponseBody())
                    .build()
            }
        }

    private val repository =
        ApiWatchZoneRepository(ApiClient("https://api-dev.towncrierapp.uk", transport, FakeAuthenticationService()))

    @BeforeEach
    fun setUp() {
        Dispatchers.setMain(UnconfinedTestDispatcher())
    }

    @AfterEach
    fun tearDown() {
        Dispatchers.resetMain()
    }

    private suspend fun saveUntouched(editing: uk.towncrierapp.domain.watchzones.WatchZone) {
        val editor =
            WatchZoneEditorViewModel(
                FakePostcodeGeocoder(),
                repository,
                MutableStateFlow(SubscriptionTier.PRO),
                editing,
                catalogRepository = FakeWorkTagCatalogRepository(),
            )
        editor.save()
        editor.uiState.first { it.saveCompleted }
    }

    @Test
    fun `saving a custom-shape zone untouched sends its boundary and settings back unchanged`() =
        runTest {
            val entities = AccountEntities()
            val row = repository.zones().single()
            entities.remember(row)
            val route = watchZoneEditorDestinationFor(row)
            assertEquals(WatchZoneEditorDestination(zoneId = "wz-1"), route)

            saveUntouched(entities.zone(WatchZoneId(route.zoneId!!))!!)

            val sent = patches.single()
            assertEquals(true, sent.contains(""""boundary":$boundary"""), sent)
            assertEquals(true, sent.contains(""""name":"Field""""), sent)
            assertEquals(true, sent.contains(""""pushEnabled":false,"emailInstantEnabled":false"""), sent)
            assertEquals(false, sent.contains("workTag"), "the server keeps a filter it is not sent: $sent")
        }

    @Test
    fun `a restored editor route reads the zone, boundary included, from the list`() =
        runTest {
            saveUntouched(repository.zone(WatchZoneId("wz-1")))

            assertEquals(true, patches.single().contains(""""boundary":$boundary"""), patches.single())
        }

    @Test
    fun `a restored editor route for a zone that has gone is an error`() =
        runTest {
            assertFailsWith<DomainError.Unexpected> { repository.zone(WatchZoneId("wz-gone")) }
        }
}
