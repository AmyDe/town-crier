package uk.towncrierapp.presentation.features.anonymous

import androidx.lifecycle.SavedStateHandle
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.anonymous.FakeAnonymousAreaRepository
import uk.towncrierapp.domain.anonymous.anAnonymousArea
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.FakePostcodeGeocoder
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertNull

private val london = Coordinate(51.5, -0.14)

@ExtendWith(MainDispatcherExtension::class)
class AnonymousZoneEditorViewModelTest {
    private val stored = anAnonymousArea(name = "Home", postcode = "CB1 2AD", radiusMetres = 800.0)
    private val areas = FakeAnonymousAreaRepository(stored)
    private val geocoder = FakePostcodeGeocoder(Result.success(london))
    private val savedState = SavedStateHandle()

    private fun viewModel() = AnonymousZoneEditorViewModel(geocoder, areas, savedState)

    @Test
    fun `starts from the stored area with an empty postcode field`() {
        val state = viewModel().uiState.value

        assertEquals("Home", state.name)
        assertEquals("", state.postcodeInput)
        assertEquals(800f, state.radiusMetres)
        assertEquals(stored.centre, state.centre)
        assertEquals(true, state.canSave)
    }

    @Test
    fun `saving keeps the id and writes the name and radius`() =
        runTest {
            val sut = viewModel()
            sut.onNameChange("  Allotment ")
            sut.onRadiusChange(5_000f)

            sut.save()

            assertEquals(stored.copy(name = "Allotment", radiusMetres = 5_000.0), areas.current)
            assertEquals(true, sut.uiState.value.isSaved)
        }

    @Test
    fun `looking up a postcode moves the area, and saving writes it`() =
        runTest {
            val sut = viewModel()
            sut.onPostcodeChange("sw1a 1aa")

            sut.lookUp()
            sut.save()

            assertEquals(listOf("SW1A 1AA"), geocoder.geocodeCalls)
            assertEquals(london, areas.current?.centre)
            assertEquals("SW1A 1AA", areas.current?.postcode?.value)
            assertEquals("Home", areas.current?.name)
        }

    @Test
    fun `a postcode that was typed but not looked up changes nothing`() =
        runTest {
            val sut = viewModel()
            sut.onPostcodeChange("SW1A 1AA")

            sut.save()

            assertEquals(stored, areas.current)
        }

    @Test
    fun `looking up fills a blank name with the postcode`() =
        runTest {
            val sut = viewModel()
            sut.onNameChange(" ")
            sut.onPostcodeChange("SW1A 1AA")

            sut.lookUp()

            assertEquals("SW1A 1AA", sut.uiState.value.name)
        }

    @Test
    fun `a blank name cannot be saved`() =
        runTest {
            val sut = viewModel()
            sut.onNameChange("   ")

            sut.save()

            assertEquals(false, sut.uiState.value.canSave)
            assertEquals(stored, areas.current)
        }

    @Test
    fun `a malformed postcode is refused without a lookup`() =
        runTest {
            val sut = viewModel()
            sut.onPostcodeChange("nope")

            sut.lookUp()

            assertEquals(DomainError.InvalidPostcode("nope"), sut.uiState.value.error)
            assertEquals(emptyList(), geocoder.geocodeCalls)
        }

    @Test
    fun `a failed lookup is reported and leaves the area where it was`() =
        runTest {
            geocoder.geocodeResult = Result.failure(DomainError.NetworkUnavailable)
            val sut = viewModel()
            sut.onPostcodeChange("SW1A 1AA")

            sut.lookUp()

            assertEquals(DomainError.NetworkUnavailable, sut.uiState.value.error)
            assertEquals(stored.centre, sut.uiState.value.centre)
            assertEquals(false, sut.uiState.value.isLookingUp)
            sut.onPostcodeChange("SW1A 1A")
            assertNull(sut.uiState.value.error)
        }

    @Test
    fun `the same failure again counts as a new failure`() =
        runTest {
            geocoder.geocodeResult = Result.failure(DomainError.NetworkUnavailable)
            val sut = viewModel()
            sut.onPostcodeChange("SW1A 1AA")
            sut.lookUp()
            val first = sut.uiState.value.failureCount

            sut.lookUp()

            assertEquals(first + 1, sut.uiState.value.failureCount)
            sut.onPostcodeChange("nope")
            sut.lookUp()
            sut.lookUp()
            assertEquals(first + 3, sut.uiState.value.failureCount)
        }

    @Test
    fun `an edit comes back after process death`() =
        runTest {
            viewModel().apply {
                onNameChange("Allotment")
                onRadiusChange(1_200f)
                onPostcodeChange("SW1A 1AA")
                lookUp()
            }

            val restored = viewModel()

            assertEquals("Allotment", restored.uiState.value.name)
            assertEquals("SW1A 1AA", restored.uiState.value.postcodeInput)
            assertEquals(1_200f, restored.uiState.value.radiusMetres)
            assertEquals(london, restored.uiState.value.centre)
            restored.save()
            assertEquals("SW1A 1AA", areas.current?.postcode?.value)
        }
}
