package uk.towncrierapp.presentation.features.conversion

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.anonymous.FakeAnonymousAreaRepository
import uk.towncrierapp.domain.anonymous.anAnonymousArea
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNotNull
import kotlin.test.assertTrue
import kotlin.test.assertNull

@ExtendWith(MainDispatcherExtension::class)
class AreaConversionViewModelTest {
    private val area = anAnonymousArea(name = "Allotment", radiusMetres = 1_500.0, centre = Coordinate(52.2, 0.12))
    private val areas = FakeAnonymousAreaRepository(area)
    private val zones = FakeWatchZoneRepository()

    private fun viewModel() = AreaConversionViewModel(areas, zones, newId = { "wz-new" })

    @Test
    fun `a stored area is offered in a row, with no sheet and nothing sent`() {
        val state = viewModel().uiState.value

        assertEquals(area, state.area)
        assertEquals(true, state.showsRow)
        assertEquals(false, state.isSheetShown)
        assertEquals(emptyList(), zones.createCalls)
    }

    @Test
    fun `after onboarding the sheet opens if an area is left`() {
        val sut = viewModel()

        sut.offerAfterOnboarding()

        assertEquals(true, sut.uiState.value.isSheetShown)
    }

    @Test
    fun `after onboarding there is no sheet without an area`() {
        val sut = AreaConversionViewModel(FakeAnonymousAreaRepository(), zones)

        sut.offerAfterOnboarding()

        assertEquals(false, sut.uiState.value.isSheetShown)
        assertEquals(false, sut.uiState.value.showsRow)
    }

    @Test
    fun `adding creates the zone, then removes the area and closes the sheet`() =
        runTest {
            val sut = viewModel()
            sut.openSheet()

            sut.add()

            val created = zones.createCalls.single()
            assertEquals("wz-new", created.id.value)
            assertEquals("Allotment", created.name)
            assertEquals(area.centre, created.centre)
            assertEquals(1_500.0, created.radiusMetres)
            assertNull(areas.current)
            assertEquals(false, sut.uiState.value.isSheetShown)
            assertEquals(false, sut.uiState.value.showsRow)
            assertEquals(1, sut.uiState.value.addedCount)
        }

    @Test
    fun `only one save runs at a time`() =
        runTest {
            val gate = CompletableDeferred<Unit>()
            zones.beforeWrite = { gate.await() }
            val sut = viewModel()

            sut.add()
            sut.add()

            assertEquals(1, zones.createCalls.size)
            assertEquals(true, sut.uiState.value.isSaving)
            assertEquals(area, areas.current)
            gate.complete(Unit)
            assertEquals(false, sut.uiState.value.isSaving)
        }

    @Test
    fun `a plan limit is shown and the area stays`() =
        runTest {
            zones.createFailWith = DomainError.InsufficientEntitlement("watchZones")
            val sut = viewModel()
            sut.openSheet()

            sut.add()

            assertEquals(DomainError.InsufficientEntitlement("watchZones"), sut.uiState.value.error)
            assertEquals(true, sut.uiState.value.isSheetShown)
            assertEquals(area, areas.current)
        }

    @Test
    fun `a repeated failure counts again, and closing the sheet drops the error`() =
        runTest {
            zones.createFailWith = DomainError.NetworkUnavailable
            val sut = viewModel()
            sut.openSheet()

            sut.add()
            sut.add()
            assertEquals(2, sut.uiState.value.failureCount)

            sut.closeSheet()
            assertNull(sut.uiState.value.error)
            assertEquals(area, areas.current)
        }

    @Test
    fun `keeping for later hides the row and keeps the area`() =
        runTest {
            val sut = viewModel()
            sut.requestDiscard()

            sut.keepForLater()

            assertEquals(false, sut.uiState.value.isConfirmingDiscard)
            assertEquals(false, sut.uiState.value.showsRow)
            assertEquals(area, areas.current)
        }

    @Test
    fun `deleting removes the area and sends nothing`() =
        runTest {
            val sut = viewModel()
            sut.requestDiscard()

            sut.discard()

            assertNull(areas.current)
            assertEquals(false, sut.uiState.value.showsRow)
            assertEquals(emptyList(), zones.createCalls)
        }

    @Test
    fun `an area the account already has as a zone is removed`() =
        runTest {
            val sut = viewModel()

            sut.removeIfAlreadyAZone(
                listOf(aWatchZone(centre = Coordinate(52.20005, 0.12005), radiusMetres = 1_500.0)),
            )

            assertNull(areas.current)
        }

    @Test
    fun `a zone somewhere else or of another size leaves the area`() =
        runTest {
            val sut = viewModel()

            sut.removeIfAlreadyAZone(
                listOf(
                    aWatchZone(centre = Coordinate(52.2002, 0.12), radiusMetres = 1_500.0),
                    aWatchZone(centre = Coordinate(52.2, 0.1202), radiusMetres = 1_500.0),
                    aWatchZone(centre = Coordinate(52.2, 0.12), radiusMetres = 1_600.0),
                ),
            )

            assertEquals(area, areas.current)
        }

    @Test
    fun `a radius that lost precision on the way to the server still matches`() =
        runTest {
            val precise = anAnonymousArea(radiusMetres = 1_000.1, centre = area.centre)
            val stored = FakeAnonymousAreaRepository(precise)
            val sut = AreaConversionViewModel(stored, zones)

            sut.removeIfAlreadyAZone(
                listOf(aWatchZone(centre = area.centre, radiusMetres = 1_000.1f.toDouble())),
            )

            assertNull(stored.current)
        }

    @Test
    fun `a plan limit asks for the plans and keeps the area`() =
        runTest {
            zones.createFailWith = DomainError.InsufficientEntitlement("personal")
            val sut = viewModel()
            sut.offerAfterOnboarding()

            sut.add()

            assertTrue(sut.uiState.value.isPlanRefused)
            assertNull(sut.uiState.value.error)
            assertNotNull(sut.uiState.value.area)
            assertTrue(sut.uiState.value.isSheetShown)
            sut.onPlansShown()
            assertFalse(sut.uiState.value.isPlanRefused)
        }
}
