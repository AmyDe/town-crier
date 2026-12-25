package uk.towncrierapp.presentation.features.map

import kotlinx.coroutines.CompletableDeferred
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.FakePlanningApplicationRepository
import uk.towncrierapp.domain.applications.FakeSavedApplicationRepository
import uk.towncrierapp.domain.applications.aPlanningApplication
import uk.towncrierapp.domain.applications.aSavedApplication
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.map.FakeMapPreferencesStore
import uk.towncrierapp.domain.map.aMapViewport
import uk.towncrierapp.domain.map.aSingleMemberMapCluster
import uk.towncrierapp.domain.map.aStackedMapCluster
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** Every action on the map that fails says so, and the message goes away once it no longer applies. */
@ExtendWith(MainDispatcherExtension::class)
class MapViewModelFailureTest {
    private val application = aPlanningApplication()
    private val planning =
        FakePlanningApplicationRepository().apply { fetchClustersResult = listOf(aSingleMemberMapCluster()) }
    private val saved = FakeSavedApplicationRepository()
    private val zones = FakeWatchZoneRepository(mutableListOf(aWatchZone()))
    private val sut by lazy {
        MapViewModel(
            planning,
            zones,
            saved,
            FakeMapPreferencesStore(),
            debounceMillis = 0,
            framingGraceMillis = 0,
        )
    }
    private val offline = DomainError.NetworkUnavailable

    @Test
    fun `a pin that cannot be read says so and can be tapped again from the message`() {
        val pin = aSingleMemberMapCluster()
        planning.detailFailWith = offline

        sut.onClusterTapped(pin)

        assertEquals(TapFailure(pin, offline), sut.uiState.value.tapFailure)
        assertNull(sut.uiState.value.selectedApplication)
    }

    @Test
    fun `a stacked cell that cannot be read says so`() {
        val stack = aStackedMapCluster()
        planning.detailFailWith = offline

        sut.onClusterTapped(stack)

        assertEquals(TapFailure(stack, offline), sut.uiState.value.tapFailure)
        assertNull(sut.uiState.value.stackedApplications)
    }

    @Test
    fun `a new tap clears the message of the last one`() {
        planning.detailFailWith = offline
        sut.onClusterTapped(aSingleMemberMapCluster())
        planning.detailFailWith = null

        sut.onClusterTapped(aSingleMemberMapCluster())

        assertNull(sut.uiState.value.tapFailure)
    }

    @Test
    fun `a failed save flips the bookmark back and says so in the sheet`() {
        saved.saveFailWith = offline
        sut.selectFromStack(application)

        sut.toggleSaveSelectedApplication()

        assertFalse(sut.uiState.value.isSelectedApplicationSaved)
        assertEquals(offline, sut.uiState.value.saveError)
    }

    @Test
    fun `a failed unsave flips the bookmark back and says so in the sheet`() {
        saved.stored = mutableListOf(aSavedApplication(applicationUid = application.id))
        saved.unsaveFailWith = offline
        sut.selectFromStack(application)

        sut.toggleSaveSelectedApplication()

        assertTrue(sut.uiState.value.isSelectedApplicationSaved)
        assertEquals(offline, sut.uiState.value.saveError)
    }

    @Test
    fun `trying the bookmark again, or closing the sheet, clears its message`() {
        saved.saveFailWith = offline
        sut.selectFromStack(application)
        sut.toggleSaveSelectedApplication()
        saved.saveFailWith = null

        sut.toggleSaveSelectedApplication()
        assertNull(sut.uiState.value.saveError)

        saved.unsaveFailWith = offline
        sut.toggleSaveSelectedApplication()
        sut.dismissSheet()
        assertNull(sut.uiState.value.saveError)
    }

    @Test
    fun `a filter whose pins cannot be fetched keeps the old pins and the chips, and says so`() {
        sut.load()
        planning.fetchClustersFailWith = offline

        sut.applyStatusFilter(ApplicationStatus.Rejected)

        assertEquals(offline, sut.uiState.value.error)
        assertEquals(1, sut.uiState.value.clusters.size)
        assertTrue(sut.uiState.value.showStatusFilters)
    }

    @Test
    fun `retrying the pins asks again for the visible area with the chosen status`() {
        sut.load()
        val panned = aMapViewport(west = 1.0, south = 51.0, east = 1.1, north = 51.1)
        sut.onCameraIdle(panned)
        planning.fetchClustersFailWith = offline
        sut.applyStatusFilter(ApplicationStatus.Rejected)
        planning.fetchClustersFailWith = null

        sut.retry()

        val call = planning.fetchClustersCalls.last()
        assertEquals(panned to ApplicationStatus.Rejected, call.viewport to call.status)
        assertNull(sut.uiState.value.error)
    }

    @Test
    fun `the next pins that arrive clear both messages`() {
        sut.load()
        planning.detailFailWith = offline
        sut.onClusterTapped(aSingleMemberMapCluster())
        planning.fetchClustersFailWith = offline
        sut.onCameraIdle(aMapViewport())
        planning.fetchClustersFailWith = null

        sut.onCameraIdle(aMapViewport())

        assertNull(sut.uiState.value.error)
        assertNull(sut.uiState.value.tapFailure)
    }

    @Test
    fun `a fetch that a newer one cancels is not a failure`() {
        sut.load()
        planning.beforeFetchClusters = { CompletableDeferred<Unit>().await() }
        sut.onCameraIdle(aMapViewport())

        sut.onCameraIdle(aMapViewport())

        assertNull(sut.uiState.value.error)
    }

    @Test
    fun `retrying a failed reload of the zones reads them again and clears the message`() {
        sut.load()
        zones.zonesFailWith = offline
        sut.load()
        zones.zonesFailWith = null

        sut.retry()

        assertEquals(3, zones.zonesCallCount)
        assertNull(sut.uiState.value.error)
    }

    @Test
    fun `a retry that fails again keeps the message`() {
        sut.load()
        zones.zonesFailWith = offline
        sut.load()

        sut.retry()

        assertEquals(3, zones.zonesCallCount)
        assertEquals(offline, sut.uiState.value.error)
    }

    @Test
    fun `pins that arrive do not clear the message of a failed zone read`() {
        sut.load()
        zones.zonesFailWith = offline
        sut.load()

        sut.onCameraIdle(aMapViewport())

        assertEquals(offline, sut.uiState.value.error)
    }

    @Test
    fun `retrying the pins does not read the zones or move the camera`() {
        sut.load()
        val framing = sut.uiState.value.framingKey
        planning.fetchClustersFailWith = offline
        sut.onCameraIdle(aMapViewport())
        planning.fetchClustersFailWith = null

        sut.retry()

        assertEquals(1, zones.zonesCallCount)
        assertEquals(framing, sut.uiState.value.framingKey)
        assertNull(sut.uiState.value.zoomTarget)
        assertNull(sut.uiState.value.error)
    }

    @Test
    fun `one retry recovers from a failed zone read and failed pins together`() {
        sut.load()
        val panned = aMapViewport(west = 1.0, south = 51.0, east = 1.1, north = 51.1)
        sut.onCameraIdle(panned)
        sut.applyStatusFilter(ApplicationStatus.Rejected)
        zones.zonesFailWith = offline
        sut.load()
        planning.fetchClustersFailWith = offline
        val moved = panned.copy(east = 1.2)
        sut.onCameraIdle(moved)
        zones.zonesFailWith = null
        planning.fetchClustersFailWith = null

        sut.retry()

        val call = planning.fetchClustersCalls.last()
        assertEquals(moved to ApplicationStatus.Rejected, call.viewport to call.status)
        assertEquals(3, zones.zonesCallCount)
        assertNull(sut.uiState.value.error)
    }

    @Test
    fun `a failed zone read can be retried while pins are still on their way`() {
        sut.load()
        zones.zonesFailWith = offline
        sut.load()
        planning.beforeFetchClusters = { CompletableDeferred<Unit>().await() }
        sut.onCameraIdle(aMapViewport())
        zones.zonesFailWith = null

        sut.retry()

        assertEquals(3, zones.zonesCallCount)
    }
}
