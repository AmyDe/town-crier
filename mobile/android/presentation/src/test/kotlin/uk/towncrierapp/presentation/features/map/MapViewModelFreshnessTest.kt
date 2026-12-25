package uk.towncrierapp.presentation.features.map

import kotlinx.coroutines.CompletableDeferred
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.FakePlanningApplicationRepository
import uk.towncrierapp.domain.applications.FakeSavedApplicationRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.map.FakeMapPreferencesStore
import uk.towncrierapp.domain.map.aMapViewport
import uk.towncrierapp.domain.map.aSingleMemberMapCluster
import uk.towncrierapp.domain.map.area
import uk.towncrierapp.domain.map.framingKey
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.domain.watchzones.aCoordinate
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.features.ScreenPhase
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

@ExtendWith(MainDispatcherExtension::class)
class MapViewModelFreshnessTest {
    private val home = aWatchZone(id = WatchZoneId("wz-home"), name = "Home")
    private val office = aWatchZone(id = WatchZoneId("wz-office"), name = "Office")
    private val zones = FakeWatchZoneRepository(mutableListOf(home, office))
    private val planning =
        FakePlanningApplicationRepository().apply { fetchClustersResult = listOf(aSingleMemberMapCluster()) }
    private val sut by lazy {
        MapViewModel(
            planning,
            zones,
            FakeSavedApplicationRepository(),
            FakeMapPreferencesStore(),
            framingGraceMillis = 0,
        )
    }

    private fun hold() {
        planning.beforeFetchClusters = { CompletableDeferred<Unit>().await() }
    }

    @Test
    fun `a screen that has not loaded yet is loading`() {
        assertEquals(ScreenPhase.Loading, sut.uiState.value.phase)
    }

    @Test
    fun `an offline first load is an error that can be retried`() {
        zones.zonesFailWith = DomainError.NetworkUnavailable

        sut.load()

        assertEquals(ScreenPhase.Failed(DomainError.NetworkUnavailable), sut.uiState.value.phase)
    }

    @Test
    fun `a failed return to the tab with a zone on screen reports the error and keeps the zone and the pins`() {
        sut.load()
        zones.zonesFailWith = DomainError.NetworkUnavailable

        sut.load()

        val state = sut.uiState.value
        assertEquals(DomainError.NetworkUnavailable, state.error)
        assertEquals(ScreenPhase.Content, state.phase)
        assertEquals(home, state.selectedZone)
        assertEquals(1, state.clusters.size)
        assertFalse(state.isLoading)
    }

    @Test
    fun `switching zone shows loading while the pins are on their way`() {
        sut.load()
        hold()

        sut.selectZone(office)

        assertTrue(sut.uiState.value.isLoading)
    }

    @Test
    fun `changing the filter with no pins shows loading while they are on their way`() {
        planning.fetchClustersResult = emptyList()
        sut.load()
        hold()

        sut.applyStatusFilter(ApplicationStatus.Permitted)

        assertTrue(sut.uiState.value.isLoading)
    }

    @Test
    fun `a reload shows no spinner over the map and keeps the area the user panned to`() {
        val sut =
            MapViewModel(
                planning,
                zones,
                FakeSavedApplicationRepository(),
                FakeMapPreferencesStore(),
                debounceMillis = 0,
                framingGraceMillis = 0,
            )
        sut.load()
        val panned = aMapViewport(west = 1.0, south = 51.0, east = 1.1, north = 51.1)
        sut.onCameraIdle(panned)
        hold()

        sut.load()

        assertFalse(sut.uiState.value.isLoading)
        assertEquals(panned, planning.fetchClustersCalls.last().viewport)
    }

    @Test
    fun `an edited zone is refreshed and the camera reframes it`() {
        sut.load()
        val moved = aWatchZone(id = home.id, name = "Home", centre = aCoordinate(latitude = 53.0))
        zones.stored = mutableListOf(moved, office)

        sut.load()

        val viewport = moved.area.framing
        assertEquals(moved, sut.uiState.value.selectedZone)
        assertEquals(moved.framingKey, sut.uiState.value.framingKey)
        assertEquals(viewport, planning.fetchClustersCalls.last().viewport)
    }

    @Test
    fun `deleting the selected zone falls back to another and drops its pins and filter`() {
        sut.load()
        sut.applyStatusFilter(ApplicationStatus.Permitted)
        zones.stored = mutableListOf(office)
        hold()

        sut.load()

        assertEquals(office, sut.uiState.value.selectedZone)
        assertNull(sut.uiState.value.selectedStatusFilter)
        assertEquals(emptyList(), sut.uiState.value.clusters)
        assertTrue(sut.uiState.value.isLoading)
    }

    @Test
    fun `a load whose pins are slower than a zone switch is cancelled`() {
        val first = CompletableDeferred<Unit>()
        planning.beforeFetchClusters = { if (it.zoneId == home.id) first.await() }
        sut.load()

        planning.fetchClustersResult = emptyList()
        sut.selectZone(office)
        planning.fetchClustersResult = listOf(aSingleMemberMapCluster())
        first.complete(Unit)

        assertEquals(office, sut.uiState.value.selectedZone)
        assertEquals(emptyList(), sut.uiState.value.clusters)
    }

    @Test
    fun `a second load while one is in flight does not fetch again`() {
        hold()
        sut.load()

        sut.load()

        assertEquals(1, zones.zonesCallCount)
        assertEquals(1, planning.fetchClustersCalls.size)
    }

    @Test
    fun `a zone with no pins keeps the map up, and a reload picks up new ones`() {
        planning.fetchClustersResult = emptyList()
        sut.load()
        assertEquals(ScreenPhase.Content, sut.uiState.value.phase)

        planning.fetchClustersResult = listOf(aSingleMemberMapCluster())
        sut.load()

        assertEquals(1, sut.uiState.value.clusters.size)
    }

    @Test
    fun `a failed first fetch is reported over a map that stays up`() {
        planning.fetchClustersFailWith = DomainError.NetworkUnavailable

        sut.load()

        assertEquals(DomainError.NetworkUnavailable, sut.uiState.value.error)
        assertEquals(ScreenPhase.Content, sut.uiState.value.phase)
    }
}
