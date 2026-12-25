package uk.towncrierapp.presentation.features.anonymous

import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.anonymous.FakeAnonymousAreaRepository
import uk.towncrierapp.domain.anonymous.FakePublicApplicationRepository
import uk.towncrierapp.domain.anonymous.PublicCluster
import uk.towncrierapp.domain.anonymous.anAnonymousArea
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.applications.aPlanningApplication
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.map.MapCluster
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertNotEquals
import kotlin.test.assertNull

private val first = PlanningApplicationId("301", "24/1")
private val second = PlanningApplicationId("301", "24/2")

private fun pin(slugs: Map<PlanningApplicationId, String> = mapOf(first to "croydon")) =
    PublicCluster(MapCluster(Coordinate(52.2, 0.12), count = 1, statusCounts = emptyMap(), member = first), slugs)

private fun bubble(members: List<PlanningApplicationId> = emptyList()) =
    PublicCluster(
        MapCluster(Coordinate(52.3, 0.13), count = 2, statusCounts = emptyMap(), member = null, members = members),
        members.associateWith { "croydon" },
    )

@OptIn(ExperimentalCoroutinesApi::class)
@ExtendWith(MainDispatcherExtension::class)
class AnonymousMapViewModelTest {
    private val area = anAnonymousArea(radiusMetres = 800.0)
    private val areas = FakeAnonymousAreaRepository(area)
    private val repository = FakePublicApplicationRepository()
    private val viewport = MapViewport(0.0, 52.0, 0.2, 52.4)

    private fun viewModel() = AnonymousMapViewModel(repository, areas).also { it.load() }

    @Test
    fun `asks for the area's own framing only if the camera has reported nothing after a second`() =
        runTest {
            repository.clusterResult = listOf(pin())
            val sut = viewModel()

            testScheduler.advanceTimeBy(999)
            testScheduler.runCurrent()
            assertEquals(0, repository.clusterCalls.size)
            testScheduler.advanceUntilIdle()

            val call = repository.clusterCalls.single()
            val (framing, zoom) = MapViewport.initial(area.centre, 800.0)
            assertEquals(area.centre, call.centre)
            assertEquals(800.0, call.radiusMetres)
            assertEquals(framing, call.viewport)
            assertEquals(zoom, call.zoom)
            assertEquals(listOf(pin()), sut.uiState.value.clusters)
            assertEquals(false, sut.uiState.value.isLoading)
        }

    @Test
    fun `the camera's report is the only request for a new framing`() =
        runTest {
            val sut = viewModel()

            sut.onCameraIdle(viewport)
            testScheduler.advanceTimeBy(249)
            testScheduler.runCurrent()
            assertEquals(0, repository.clusterCalls.size)
            testScheduler.advanceUntilIdle()

            val call = repository.clusterCalls.single()
            assertEquals(area.centre, call.centre)
            assertEquals(viewport, call.viewport)
        }

    @Test
    fun `a report of what was last asked for sends nothing, and a tab return reads it once`() =
        runTest {
            val sut = viewModel()
            sut.onCameraIdle(viewport)
            testScheduler.advanceUntilIdle()

            sut.onCameraIdle(viewport)
            testScheduler.advanceUntilIdle()
            assertEquals(1, repository.clusterCalls.size)

            sut.load()
            sut.onCameraIdle(viewport)
            testScheduler.advanceUntilIdle()
            assertEquals(2, repository.clusterCalls.size)
        }

    @Test
    fun `a failed read is asked for again when the camera reports it again`() =
        runTest {
            repository.failWith = DomainError.NetworkUnavailable
            val sut = viewModel()
            sut.onCameraIdle(viewport)
            testScheduler.advanceUntilIdle()

            sut.onCameraIdle(viewport)
            testScheduler.advanceUntilIdle()

            assertEquals(2, repository.clusterCalls.size)
        }

    @Test
    fun `a postcode change alone moves the framing, drops the old pins and asks once`() =
        runTest {
            repository.clusterResult = listOf(pin())
            val sut = viewModel()
            sut.onCameraIdle(viewport)
            testScheduler.advanceUntilIdle()
            val framedBefore = sut.uiState.value.framingKey
            repository.clusterCalls.clear()

            val moved = anAnonymousArea(postcode = "SW1A 1AA", centre = Coordinate(51.5, -0.14), radiusMetres = 800.0)
            areas.save(moved)
            sut.load()

            assertNotEquals(framedBefore, sut.uiState.value.framingKey)
            assertEquals(
                moved.centre,
                sut.uiState.value.area
                    ?.centre,
            )
            assertEquals(emptyList(), sut.uiState.value.clusters)
            sut.onCameraIdle(MapViewport(-0.2, 51.4, -0.1, 51.6))
            testScheduler.advanceUntilIdle()
            assertEquals(moved.centre, repository.clusterCalls.single().centre)
        }

    @Test
    fun `an area saved while the map is away is read once, when the map appears`() =
        runTest {
            val sut = viewModel()
            sut.onCameraIdle(viewport)
            testScheduler.advanceUntilIdle()
            repository.clusterCalls.clear()
            val moved = anAnonymousArea(centre = Coordinate(51.5, -0.14), radiusMetres = 800.0)
            val newViewport = MapViewport(-0.2, 51.4, -0.1, 51.6)

            areas.save(moved)
            testScheduler.advanceUntilIdle()
            assertEquals(0, repository.clusterCalls.size)

            sut.load()
            testScheduler.advanceTimeBy(300)
            sut.onCameraIdle(newViewport)
            testScheduler.advanceUntilIdle()

            val call = repository.clusterCalls.single()
            assertEquals(moved.centre to newViewport, call.centre to call.viewport)
        }

    @Test
    fun `a radius change moves the framing and closes the sheets`() =
        runTest {
            repository.bySlugResults["24/1"] = aPlanningApplication(id = first)
            val sut = viewModel()
            testScheduler.advanceUntilIdle()
            sut.onClusterTapped(pin())
            testScheduler.advanceUntilIdle()
            val framedBefore = sut.uiState.value.framingKey

            areas.save(area.copy(radiusMetres = 1_200.0))
            sut.load()

            assertNotEquals(framedBefore, sut.uiState.value.framingKey)
            assertNull(sut.uiState.value.selectedApplication)
        }

    @Test
    fun `a failure keeps the pins already on the map and says nothing`() =
        runTest {
            repository.clusterResult = listOf(pin())
            val sut = viewModel()
            testScheduler.advanceUntilIdle()
            repository.failWith = DomainError.NetworkUnavailable

            sut.onCameraIdle(viewport)
            testScheduler.advanceUntilIdle()

            assertEquals(listOf(pin()), sut.uiState.value.clusters)
            assertNull(sut.uiState.value.error)
        }

    @Test
    fun `a failure with no pins is reported and retry fetches again`() =
        runTest {
            repository.failWith = DomainError.NetworkUnavailable
            val sut = viewModel()
            testScheduler.advanceUntilIdle()
            assertEquals(DomainError.NetworkUnavailable, sut.uiState.value.error)
            repository.failWith = null
            repository.clusterResult = listOf(pin())

            sut.retry()
            testScheduler.advanceUntilIdle()

            assertNull(sut.uiState.value.error)
            assertEquals(listOf(pin()), sut.uiState.value.clusters)
        }

    @Test
    fun `a pin opens its summary, read by slug and bare reference`() =
        runTest {
            val application = aPlanningApplication(id = first)
            repository.bySlugResults["24/1"] = application
            val sut = viewModel()

            sut.onClusterTapped(pin())
            testScheduler.advanceUntilIdle()

            assertEquals(listOf("croydon" to "24/1"), repository.bySlugCalls)
            assertEquals(application, sut.uiState.value.selectedApplication)
        }

    @Test
    fun `a pin with no slug or a failed read does nothing`() =
        runTest {
            val sut = viewModel()

            sut.onClusterTapped(pin(slugs = emptyMap()))
            sut.onClusterTapped(pin())
            testScheduler.advanceUntilIdle()

            assertEquals(1, repository.bySlugCalls.size)
            assertNull(sut.uiState.value.selectedApplication)
        }

    @Test
    fun `a bubble that can split zooms in on itself`() =
        runTest {
            val sut = viewModel()

            sut.onClusterTapped(bubble())

            assertEquals(Coordinate(52.3, 0.13), sut.uiState.value.zoomTarget)
            sut.consumeZoomTarget()
            assertNull(sut.uiState.value.zoomTarget)
        }

    @Test
    fun `a stacked bubble lists its members in the server's order`() =
        runTest {
            repository.bySlugResults["24/1"] = aPlanningApplication(id = first)
            repository.bySlugResults["24/2"] = aPlanningApplication(id = second)
            val sut = viewModel()

            sut.onClusterTapped(bubble(listOf(second, first)))
            testScheduler.advanceUntilIdle()

            assertEquals(
                listOf(second, first),
                sut.uiState.value.stackedApplications
                    ?.map { it.id },
            )
        }

    @Test
    fun `a stacked bubble shows nothing unless every member can be read`() =
        runTest {
            repository.bySlugResults["24/1"] = aPlanningApplication(id = first)
            val sut = viewModel()

            sut.onClusterTapped(bubble(listOf(first, second)))
            testScheduler.advanceUntilIdle()

            assertNull(sut.uiState.value.stackedApplications)
        }

    @Test
    fun `choosing from the list opens the summary, and detail takes it`() =
        runTest {
            val application = aPlanningApplication(id = first)
            val sut = viewModel()

            sut.selectFromStack(application)

            assertNull(sut.uiState.value.stackedApplications)
            assertEquals(application, sut.takeSelectionForDetail())
            assertNull(sut.uiState.value.selectedApplication)
        }
}
