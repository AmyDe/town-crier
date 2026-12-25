package uk.towncrierapp.presentation.features.watchzones

import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.FakePostcodeGeocoder
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.FakeWorkTagCatalogRepository
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

@ExtendWith(MainDispatcherExtension::class)
class WatchZoneEditorViewModelPostcodeTest {
    private val geocoder = FakePostcodeGeocoder()

    // Built on first use, after the extension has replaced the main dispatcher.
    private val viewModel by lazy {
        WatchZoneEditorViewModel(
            geocoder,
            FakeWatchZoneRepository(),
            MutableStateFlow(SubscriptionTier.FREE),
            catalogRepository = FakeWorkTagCatalogRepository(),
        )
    }

    @Test
    fun `a postcode that is not a UK postcode is refused without a request`() {
        viewModel.updatePostcode("sw1a")

        viewModel.submitPostcode()

        assertEquals(DomainError.InvalidPostcode("sw1a"), viewModel.uiState.value.bannerError)
        assertTrue(geocoder.geocodeCalls.isEmpty())
        assertNull(viewModel.uiState.value.geocodedCoordinate)
    }

    @Test
    fun `the normalised postcode is looked up and becomes the default name`() {
        viewModel.updatePostcode("  cb1 2ad ")

        viewModel.submitPostcode()

        assertEquals(listOf("CB1 2AD"), geocoder.geocodeCalls)
        assertEquals("CB1 2AD", viewModel.uiState.value.name)
    }

    @Test
    fun `the same refused postcode submitted again counts as a new failure`() {
        viewModel.updatePostcode("sw1a")
        viewModel.submitPostcode()
        val first = viewModel.uiState.value.failureCount

        viewModel.submitPostcode()

        assertEquals(first + 1, viewModel.uiState.value.failureCount)
    }

    @Test
    fun `a second lookup that fails the same way counts as a new failure`() {
        geocoder.geocodeResult = Result.failure(DomainError.NetworkUnavailable)
        viewModel.updatePostcode("CB1 2AD")
        viewModel.submitPostcode()
        val first = viewModel.uiState.value.failureCount

        viewModel.submitPostcode()

        assertEquals(first + 1, viewModel.uiState.value.failureCount)
    }
}
