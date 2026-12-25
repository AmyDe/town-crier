package uk.towncrierapp.presentation.features.map

import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.FakePlanningApplicationRepository
import uk.towncrierapp.domain.applications.FakeSavedApplicationRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.map.FakeMapPreferencesStore
import uk.towncrierapp.domain.map.ZoneOutline
import uk.towncrierapp.domain.map.aMapViewport
import uk.towncrierapp.domain.map.aSingleMemberMapCluster
import uk.towncrierapp.domain.map.aSplittableMapCluster
import uk.towncrierapp.domain.map.area
import uk.towncrierapp.domain.map.framingKey
import uk.towncrierapp.domain.map.zoom
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

@ExtendWith(MainDispatcherExtension::class)
class MapViewModelCameraTest {
    private val zone = aWatchZone()
    private val zones = FakeWatchZoneRepository(mutableListOf(zone))
    private val planning = FakePlanningApplicationRepository()
    private val sut by lazy {
        MapViewModel(
            planning,
            zones,
            FakeSavedApplicationRepository(),
            FakeMapPreferencesStore(),
            debounceMillis = 0,
            framingGraceMillis = 0,
        )
    }

    @Test
    fun `the zoom sent with a camera move comes from the visible span`() {
        sut.load()
        val visible = aMapViewport(west = 0.0, east = 360.0 / 4096)

        sut.onCameraIdle(visible)

        assertEquals(12, planning.fetchClustersCalls.last().zoom)
        assertEquals(visible, planning.fetchClustersCalls.last().viewport)
    }

    @Test
    fun `the area to frame is the selected zone's`() {
        sut.load()

        assertEquals(zone.area, sut.uiState.value.area)
        assertEquals(zone.framingKey, sut.uiState.value.framingKey)
    }

    @Test
    fun `with no zone the map frames and outlines the default area`() {
        zones.stored = mutableListOf()

        sut.load()

        assertEquals(
            ZoneOutline.Circle(Coordinate(51.5074, -0.1278), 2_000.0),
            sut.uiState.value.area.outline,
        )
        assertNotEquals(zone.framingKey, sut.uiState.value.framingKey)
    }

    @Test
    fun `neither a refetch nor a filter change changes what the camera frames`() {
        sut.load()
        val key = sut.uiState.value.framingKey

        sut.applyStatusFilter(ApplicationStatus.Permitted)
        sut.load()

        assertEquals(key, sut.uiState.value.framingKey)
        assertNull(sut.uiState.value.zoomTarget)
    }

    @Test
    fun `tapping a bubble asks the map to zoom in on it, with no point read`() {
        sut.load()
        val cluster = aSplittableMapCluster(coordinate = Coordinate(52.3, 0.2), count = 5)

        sut.onClusterTapped(cluster)

        assertEquals(cluster.coordinate, sut.uiState.value.zoomTarget)
        assertTrue(planning.detailCalls.isEmpty())

        sut.consumeZoomTarget()
        assertNull(sut.uiState.value.zoomTarget)
    }

    @Test
    fun `retrying after a failed first fetch shows loading and then the pins`() {
        planning.fetchClustersFailWith = DomainError.NetworkUnavailable
        sut.load()
        planning.fetchClustersFailWith = null
        planning.fetchClustersResult = listOf(aSingleMemberMapCluster())
        var wasLoading = false
        planning.beforeFetchClusters = { wasLoading = sut.uiState.value.isLoading }

        sut.applyStatusFilter(null)

        assertTrue(wasLoading)
        assertNull(sut.uiState.value.error)
        assertEquals(1, sut.uiState.value.clusters.size)
    }
}
