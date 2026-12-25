package uk.towncrierapp.presentation.features.map

import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.StandardTestDispatcher
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.advanceUntilIdle
import kotlinx.coroutines.test.resetMain
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import kotlinx.coroutines.test.setMain
import org.junit.jupiter.api.AfterEach
import org.junit.jupiter.api.BeforeEach
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.FakePlanningApplicationRepository
import uk.towncrierapp.domain.applications.FakeSavedApplicationRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.map.FakeMapPreferencesStore
import uk.towncrierapp.domain.map.aMapViewport
import uk.towncrierapp.domain.map.aSingleMemberMapCluster
import uk.towncrierapp.domain.map.area
import uk.towncrierapp.domain.map.zoom
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.features.ScreenPhase
import kotlin.test.Test
import kotlin.test.assertEquals

/** How many cluster requests the framing of an area costs, with the camera reporting what it then shows. */
@OptIn(ExperimentalCoroutinesApi::class)
class MapViewModelFramingTest {
    private val testDispatcher = StandardTestDispatcher()
    private val home = aWatchZone(id = WatchZoneId("wz-home"), name = "Home")
    private val office = aWatchZone(id = WatchZoneId("wz-office"), name = "Office")
    private val planning = FakePlanningApplicationRepository()
    private val visible = aMapViewport(west = -0.3, south = 51.3, east = 0.1, north = 51.7)

    @BeforeEach
    fun setUp() {
        Dispatchers.setMain(testDispatcher)
    }

    @AfterEach
    fun tearDown() {
        Dispatchers.resetMain()
    }

    private val sut by lazy {
        MapViewModel(
            planning,
            FakeWatchZoneRepository(mutableListOf(home, office)),
            FakeSavedApplicationRepository(),
            FakeMapPreferencesStore(),
        )
    }

    private fun TestScope.loadFramed() {
        sut.load()
        runCurrent()
        sut.onCameraIdle(visible)
        advanceUntilIdle()
    }

    @Test
    fun `the map is up, still loading, as soon as there is a zone for the camera to frame`() =
        runTest(testDispatcher) {
            sut.load()
            runCurrent()

            assertEquals(ScreenPhase.Content, sut.uiState.value.phase)
            assertEquals(true, sut.uiState.value.isLoading)
        }

    @Test
    fun `a first load sends one request, for what the camera shows`() =
        runTest(testDispatcher) {
            loadFramed()

            assertEquals(listOf(visible), planning.fetchClustersCalls.map { it.viewport })
        }

    @Test
    fun `a zone switch sends one request, for what the camera shows`() =
        runTest(testDispatcher) {
            loadFramed()
            planning.fetchClustersCalls.clear()
            val officeArea = aMapViewport(west = 1.0, south = 52.0, east = 1.4, north = 52.4)

            sut.selectZone(office)
            runCurrent()
            sut.onCameraIdle(officeArea)
            advanceUntilIdle()

            assertEquals(listOf(office.id to officeArea), planning.fetchClustersCalls.map { it.zoneId to it.viewport })
        }

    @Test
    fun `the zone's own area is fetched if the camera never reports`() =
        runTest(testDispatcher) {
            sut.load()
            advanceTimeBy(5_000)

            val call = planning.fetchClustersCalls.single()
            assertEquals(home.area.framing to home.area.framing.zoom, call.viewport to call.zoom)
        }

    @Test
    fun `a report of what is already shown sends nothing, however the camera rounds it`() =
        runTest(testDispatcher) {
            loadFramed()

            sut.onCameraIdle(visible.copy(west = visible.west + 0.000001, north = visible.north - 0.000001))
            advanceUntilIdle()

            assertEquals(1, planning.fetchClustersCalls.size)
            assertEquals(false, sut.uiState.value.isLoading)
        }

    @Test
    fun `a report that has really moved is fetched`() =
        runTest(testDispatcher) {
            loadFramed()

            sut.onCameraIdle(visible.copy(west = visible.west + 0.0001))
            advanceUntilIdle()

            assertEquals(2, planning.fetchClustersCalls.size)
        }

    @Test
    fun `panning away and straight back still ends on the area in view`() =
        runTest(testDispatcher) {
            loadFramed()

            sut.onCameraIdle(aMapViewport(west = 2.0, south = 53.0, east = 2.1, north = 53.1))
            advanceTimeBy(100)
            sut.onCameraIdle(visible)
            advanceUntilIdle()

            assertEquals(visible, planning.fetchClustersCalls.last().viewport)
        }

    @Test
    fun `a report of an area that failed is fetched again`() =
        runTest(testDispatcher) {
            planning.fetchClustersFailWith = DomainError.NetworkUnavailable
            loadFramed()

            sut.onCameraIdle(visible)
            advanceUntilIdle()

            assertEquals(2, planning.fetchClustersCalls.size)
        }

    @Test
    fun `retry, refresh and a filter change fetch the same area again`() =
        runTest(testDispatcher) {
            planning.fetchClustersResult = listOf(aSingleMemberMapCluster())
            loadFramed()

            sut.retry()
            advanceUntilIdle()
            sut.load()
            advanceUntilIdle()
            sut.applyStatusFilter(ApplicationStatus.Permitted)
            advanceUntilIdle()

            assertEquals(List(4) { visible }, planning.fetchClustersCalls.map { it.viewport })
        }
}
