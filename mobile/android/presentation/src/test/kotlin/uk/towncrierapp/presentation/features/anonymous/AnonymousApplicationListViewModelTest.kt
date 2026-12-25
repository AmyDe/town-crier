package uk.towncrierapp.presentation.features.anonymous

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.anonymous.FakeAnonymousAreaRepository
import uk.towncrierapp.domain.anonymous.FakePublicApplicationRepository
import uk.towncrierapp.domain.anonymous.anAnonymousArea
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.aPlanningApplication
import uk.towncrierapp.domain.applications.aPlanningApplicationId
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.features.ScreenPhase
import kotlin.test.assertEquals

@ExtendWith(MainDispatcherExtension::class)
class AnonymousApplicationListViewModelTest {
    private val area = anAnonymousArea(name = "CB1 2AD", radiusMetres = 800.0)
    private val areas = FakeAnonymousAreaRepository(area)
    private val repository = FakePublicApplicationRepository()

    // Not in date order, to show that the server's order is kept.
    private val rows =
        listOf(
            aPlanningApplication(id = aPlanningApplicationId(name = "b")),
            aPlanningApplication(id = aPlanningApplicationId(name = "a")),
        )

    private fun viewModel() = AnonymousApplicationListViewModel(repository, areas)

    @Test
    fun `loads the area's applications in the server's order`() =
        runTest {
            repository.nearbyResult = rows
            val sut = viewModel()

            sut.load()

            assertEquals(listOf(area.centre to 800.0), repository.nearbyCalls)
            assertEquals(rows, sut.uiState.value.applications)
            assertEquals("CB1 2AD", sut.uiState.value.areaName)
            assertEquals(ScreenPhase.Content, sut.uiState.value.phase)
        }

    @Test
    fun `an area with no applications is empty`() =
        runTest {
            val sut = viewModel()

            sut.load()

            assertEquals(ScreenPhase.Empty, sut.uiState.value.phase)
        }

    @Test
    fun `a failed load takes the list away and can be retried`() =
        runTest {
            repository.nearbyResult = rows
            val sut = viewModel()
            sut.load()
            repository.failWith = DomainError.NetworkUnavailable

            sut.load()

            assertEquals(emptyList(), sut.uiState.value.applications)
            assertEquals(ScreenPhase.Failed(DomainError.NetworkUnavailable), sut.uiState.value.phase)
            repository.failWith = null
            sut.load()
            assertEquals(ScreenPhase.Content, sut.uiState.value.phase)
        }

    @Test
    fun `each load reads the area again`() =
        runTest {
            val sut = viewModel()
            sut.load()
            val moved = anAnonymousArea(name = "SW1A 1AA", postcode = "SW1A 1AA", radiusMetres = 300.0)
            areas.save(moved)

            sut.load()

            assertEquals(moved.centre to 300.0, repository.nearbyCalls.last())
            assertEquals("SW1A 1AA", sut.uiState.value.areaName)
        }

    @Test
    fun `an area saved while the list is away is read once, when the list appears`() =
        runTest {
            val sut = viewModel()
            sut.load()
            repository.nearbyCalls.clear()
            val moved = anAnonymousArea(centre = Coordinate(51.5, -0.14), radiusMetres = 300.0)

            areas.save(moved)
            assertEquals(emptyList(), repository.nearbyCalls)
            sut.load()

            assertEquals(listOf(moved.centre to 300.0), repository.nearbyCalls)
        }

    @Test
    fun `a change of area during a load shows the new area, not the old answer`() =
        runTest {
            val oldAnswer = CompletableDeferred<List<PlanningApplication>>()
            val moved = anAnonymousArea(name = "SW1A 1AA", centre = Coordinate(51.5, -0.14))
            repository.nearbyAnswer = { if (it == area.centre) oldAnswer.await() else rows.take(1) }
            val sut = viewModel()
            sut.load()

            areas.save(moved)
            sut.load()
            oldAnswer.complete(rows)

            assertEquals(rows.take(1), sut.uiState.value.applications)
            assertEquals("SW1A 1AA", sut.uiState.value.areaName)
            assertEquals(ScreenPhase.Content, sut.uiState.value.phase)
        }

    @Test
    fun `a second load of the same area waits for the first`() =
        runTest {
            val answer = CompletableDeferred<List<PlanningApplication>>()
            repository.nearbyAnswer = { answer.await() }
            val sut = viewModel()

            sut.load()
            sut.load()

            assertEquals(1, repository.nearbyCalls.size)
            answer.complete(rows)
        }

    @Test
    fun `pull to refresh reads the list again`() =
        runTest {
            val sut = viewModel()
            sut.load()
            repository.nearbyResult = rows

            sut.refresh()

            assertEquals(rows, sut.uiState.value.applications)
            assertEquals(false, sut.uiState.value.isRefreshing)
        }

    @Test
    fun `with no area there is nothing to ask for`() =
        runTest {
            areas.clear()

            viewModel().load()

            assertEquals(emptyList(), repository.nearbyCalls)
        }
}
