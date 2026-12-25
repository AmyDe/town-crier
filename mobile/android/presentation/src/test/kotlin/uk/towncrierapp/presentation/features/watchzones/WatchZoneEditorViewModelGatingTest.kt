package uk.towncrierapp.presentation.features.watchzones

import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.FakePostcodeGeocoder
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.FakeWorkTagCatalogRepository
import uk.towncrierapp.domain.watchzones.WatchZoneLimits
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * The instant push/email toggles are paid-only: free-tier users see them
 * locked with an upsell, matching the server never delivering instant alerts
 * to free accounts.
 */
@ExtendWith(MainDispatcherExtension::class)
class WatchZoneEditorViewModelGatingTest {
    private fun makeViewModel(tier: SubscriptionTier) =
        WatchZoneEditorViewModel(
            FakePostcodeGeocoder(),
            FakeWatchZoneRepository(),
            MutableStateFlow(tier),
            catalogRepository = FakeWorkTagCatalogRepository(),
        )

    @Test
    fun `featureGate carries the tier`() {
        assertEquals(
            SubscriptionTier.FREE,
            makeViewModel(SubscriptionTier.FREE)
                .uiState.value.featureGate.tier,
        )
        assertEquals(
            SubscriptionTier.PRO,
            makeViewModel(SubscriptionTier.PRO)
                .uiState.value.featureGate.tier,
        )
    }

    @Test
    fun `free tier does not grant the instant alert entitlement`() {
        val state = makeViewModel(SubscriptionTier.FREE).uiState.value

        assertFalse(state.featureGate.hasEntitlement(state.instantAlertEntitlement))
    }

    @Test
    fun `personal and pro tiers grant the instant alert entitlement`() {
        val personal = makeViewModel(SubscriptionTier.PERSONAL).uiState.value
        assertTrue(personal.featureGate.hasEntitlement(personal.instantAlertEntitlement))

        val pro = makeViewModel(SubscriptionTier.PRO).uiState.value
        assertTrue(pro.featureGate.hasEntitlement(pro.instantAlertEntitlement))
    }

    @Test
    fun `canUnlockLargerRadius is true below Pro and false at Pro`() {
        assertTrue(makeViewModel(SubscriptionTier.FREE).uiState.value.canUnlockLargerRadius)
        assertTrue(makeViewModel(SubscriptionTier.PERSONAL).uiState.value.canUnlockLargerRadius)
        assertFalse(makeViewModel(SubscriptionTier.PRO).uiState.value.canUnlockLargerRadius)
    }

    @Test
    fun `a locked alert toggle shows the upsell inside the editor and keeps what was typed`() {
        val viewModel = makeViewModel(SubscriptionTier.FREE)
        viewModel.updateName("Allotments")

        viewModel.requestInstantAlertUpgrade()

        val state = viewModel.uiState.value
        assertEquals(EditorUpsell.INSTANT_ALERTS, state.upsell)
        assertEquals("Allotments", state.name)
        assertNull(state.error)
    }

    @Test
    fun `a tier change unlocks the larger radius and custom shape without losing what was typed`() {
        val tier = MutableStateFlow(SubscriptionTier.FREE)
        val viewModel =
            WatchZoneEditorViewModel(
                FakePostcodeGeocoder(),
                FakeWatchZoneRepository(),
                tier,
                catalogRepository = FakeWorkTagCatalogRepository(),
            )
        viewModel.updateName("Allotments")
        viewModel.updatePostcode("CB1 2AD")
        viewModel.updateRadius(900f)
        viewModel.updatePushEnabled(false)

        tier.value = SubscriptionTier.PRO

        val state = viewModel.uiState.value
        assertEquals("Allotments", state.name)
        assertEquals("CB1 2AD", state.postcode)
        assertEquals(900f, state.radiusMetres)
        assertFalse(state.pushEnabled)
        assertEquals(WatchZoneLimits(SubscriptionTier.PRO).maxRadiusMetres.toFloat(), state.maxRadiusMetres)
        assertEquals(SubscriptionTier.PRO, state.featureGate.tier)
        assertTrue(state.allowsCustomBoundary)
        assertFalse(state.canUnlockLargerRadius)
    }
}
