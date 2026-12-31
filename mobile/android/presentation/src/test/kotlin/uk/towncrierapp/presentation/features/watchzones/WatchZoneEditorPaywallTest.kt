package uk.towncrierapp.presentation.features.watchzones

import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.FakePostcodeGeocoder
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.FakeWorkTagCatalogRepository
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

@ExtendWith(MainDispatcherExtension::class)
class WatchZoneEditorPaywallTest {
    @Test
    fun `an upsell and a purchase keep the editor's input and lift its limits`() {
        val tier = MutableStateFlow(SubscriptionTier.FREE)
        val viewModel =
            WatchZoneEditorViewModel(
                FakePostcodeGeocoder(),
                FakeWatchZoneRepository(),
                tier,
                catalogRepository = FakeWorkTagCatalogRepository(),
            )
        viewModel.updateName("Allotments")
        viewModel.updatePostcode("CB1 2AB")
        viewModel.updateRadius(1_500f)
        viewModel.requestInstantAlertUpgrade()

        viewModel.dismissUpsell()
        tier.value = SubscriptionTier.PRO

        val state = viewModel.uiState.value
        assertNull(state.upsell)
        assertEquals("Allotments", state.name)
        assertEquals("CB1 2AB", state.postcode)
        assertEquals(1_500f, state.radiusMetres)
        assertEquals(10_000f, state.maxRadiusMetres)
    }
}
