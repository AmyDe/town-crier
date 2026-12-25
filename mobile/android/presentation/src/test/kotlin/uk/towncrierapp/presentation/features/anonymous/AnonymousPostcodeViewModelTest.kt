package uk.towncrierapp.presentation.features.anonymous

import androidx.lifecycle.SavedStateHandle
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.anonymous.FakeAnonymousAreaRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.FakePostcodeGeocoder
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertNull

private val cambridge = Coordinate(52.2, 0.12)

@OptIn(ExperimentalCoroutinesApi::class)
@ExtendWith(MainDispatcherExtension::class)
class AnonymousPostcodeViewModelTest {
    private val geocoder = FakePostcodeGeocoder(Result.success(cambridge))
    private val areas = FakeAnonymousAreaRepository()
    private val savedState = SavedStateHandle()

    private fun viewModel(state: SavedStateHandle = savedState) =
        AnonymousPostcodeViewModel(geocoder, areas, state, newId = { "new-area" })

    @Test
    fun `starts empty at a 2 km radius`() {
        val state = viewModel().uiState.value

        assertEquals("", state.postcode)
        assertEquals(2_000f, state.radiusMetres)
        assertEquals(false, state.canSubmit)
    }

    @Test
    fun `previews a complete postcode half a second after typing stops`() =
        runTest {
            val sut = viewModel()

            sut.onPostcodeChange("cb1 2ad")
            testScheduler.advanceTimeBy(499)
            testScheduler.runCurrent()
            assertEquals(emptyList(), geocoder.geocodeCalls)
            testScheduler.advanceTimeBy(2)
            testScheduler.runCurrent()

            assertEquals(listOf("CB1 2AD"), geocoder.geocodeCalls)
            assertEquals(cambridge, sut.uiState.value.preview)
        }

    @Test
    fun `an incomplete postcode is not looked up and takes the preview away`() =
        runTest {
            val sut = viewModel()
            sut.onPostcodeChange("CB1 2AD")
            testScheduler.advanceUntilIdle()

            sut.onPostcodeChange("CB1 2A")
            testScheduler.advanceUntilIdle()

            assertEquals(1, geocoder.geocodeCalls.size)
            assertNull(sut.uiState.value.preview)
        }

    @Test
    fun `the same postcode is not looked up twice`() =
        runTest {
            val sut = viewModel()
            sut.onPostcodeChange("CB1 2AD")
            testScheduler.advanceUntilIdle()

            sut.onPostcodeChange("cb1 2ad ")
            testScheduler.advanceUntilIdle()

            assertEquals(1, geocoder.geocodeCalls.size)
        }

    @Test
    fun `a failed preview says nothing`() =
        runTest {
            geocoder.geocodeResult = Result.failure(DomainError.NetworkUnavailable)
            val sut = viewModel()

            sut.onPostcodeChange("CB1 2AD")
            testScheduler.advanceUntilIdle()

            assertNull(sut.uiState.value.preview)
            assertNull(sut.uiState.value.error)
        }

    @Test
    fun `continue saves the area under its postcode, reusing the previewed location`() =
        runTest {
            val sut = viewModel()
            sut.onPostcodeChange("cb1 2ad")
            testScheduler.advanceUntilIdle()
            sut.onRadiusChange(700f)

            sut.submit()

            val area = checkNotNull(areas.current)
            assertEquals("new-area", area.id)
            assertEquals("CB1 2AD", area.name)
            assertEquals("CB1 2AD", area.postcode.value)
            assertEquals(cambridge, area.centre)
            assertEquals(700.0, area.radiusMetres)
            assertEquals(1, geocoder.geocodeCalls.size)
        }

    @Test
    fun `continue looks the postcode up when there is no preview yet`() =
        runTest {
            val sut = viewModel()
            sut.onPostcodeChange("CB1 2AD")

            sut.submit()

            assertEquals(listOf("CB1 2AD"), geocoder.geocodeCalls)
            assertEquals(cambridge, areas.current?.centre)
        }

    @Test
    fun `a new area replaces the stored one`() =
        runTest {
            val sut = viewModel()
            sut.onPostcodeChange("CB1 2AD")
            sut.submit()
            sut.onPostcodeChange("SW1A 1AA")

            sut.submit()

            assertEquals("SW1A 1AA", areas.current?.name)
        }

    @Test
    fun `a malformed postcode is refused without a lookup`() =
        runTest {
            val sut = viewModel()
            sut.onPostcodeChange("nope")

            sut.submit()

            assertEquals(DomainError.InvalidPostcode("nope"), sut.uiState.value.error)
            assertNull(areas.current)
            assertEquals(emptyList(), geocoder.geocodeCalls)
        }

    @Test
    fun `a failed lookup is reported and typing clears it`() =
        runTest {
            geocoder.geocodeResult = Result.failure(DomainError.GeocodingFailed("CB1 2AD"))
            val sut = viewModel()
            sut.onPostcodeChange("CB1 2AD")

            sut.submit()

            assertEquals(DomainError.GeocodingFailed("CB1 2AD"), sut.uiState.value.error)
            assertEquals(false, sut.uiState.value.isSubmitting)
            assertNull(areas.current)
            sut.onPostcodeChange("CB1 2A")
            assertNull(sut.uiState.value.error)
        }

    @Test
    fun `the typed postcode and radius come back after process death, with their preview`() =
        runTest {
            viewModel().apply {
                onPostcodeChange("CB1 2AD")
                onRadiusChange(300f)
            }

            val restored = viewModel()
            testScheduler.advanceUntilIdle()

            assertEquals("CB1 2AD", restored.uiState.value.postcode)
            assertEquals(300f, restored.uiState.value.radiusMetres)
            assertEquals(cambridge, restored.uiState.value.preview)
        }

    @Test
    fun `a repeated refusal counts as a new failure`() =
        runTest {
            val sut = viewModel()
            sut.onPostcodeChange("nope")
            sut.submit()
            sut.submit()

            assertEquals(2, sut.uiState.value.failureCount)
        }
}
