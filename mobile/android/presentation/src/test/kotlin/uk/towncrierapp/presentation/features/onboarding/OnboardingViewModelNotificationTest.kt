package uk.towncrierapp.presentation.features.onboarding

import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.onboarding.FakeOnboardingRepository
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.FakePostcodeGeocoder
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.aCoordinate
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

/** The last step: the paid variant waits for the permission answer, and the wizard completes exactly once. */
@ExtendWith(MainDispatcherExtension::class)
class OnboardingViewModelNotificationTest {
    private val watchZones = FakeWatchZoneRepository()
    private val onboarding = FakeOnboardingRepository()

    private fun aViewModelReadyToFinish(tier: SubscriptionTier): OnboardingViewModel {
        val viewModel =
            OnboardingViewModel(
                FakePostcodeGeocoder(Result.success(aCoordinate())),
                watchZones,
                onboarding,
                tier,
            )
        viewModel.advance() // Welcome -> Postcode
        viewModel.updatePostcode("SW1A 1AA")
        viewModel.submitPostcode() // Postcode -> Radius
        viewModel.confirmRadius() // Radius -> NotificationPermission
        return viewModel
    }

    @Test
    fun `free tier has no instant alert entitlement`() {
        assertFalse(aViewModelReadyToFinish(SubscriptionTier.FREE).uiState.value.hasInstantAlertEntitlement)
    }

    @Test
    fun `personal and pro tiers have the instant alert entitlement`() {
        assertTrue(aViewModelReadyToFinish(SubscriptionTier.PERSONAL).uiState.value.hasInstantAlertEntitlement)
        assertTrue(aViewModelReadyToFinish(SubscriptionTier.PRO).uiState.value.hasInstantAlertEntitlement)
    }

    @Test
    fun `asking for notification permission does not complete before the answer`() {
        val viewModel = aViewModelReadyToFinish(SubscriptionTier.PERSONAL)

        viewModel.requestNotificationPermission()

        assertTrue(viewModel.uiState.value.isRequestingPermission)
        assertFalse(viewModel.uiState.value.isComplete)
        assertTrue(watchZones.createCalls.isEmpty())
    }

    @Test
    fun `the permission answer completes the wizard`() {
        val viewModel = aViewModelReadyToFinish(SubscriptionTier.PERSONAL)
        viewModel.requestNotificationPermission()

        viewModel.onNotificationPermissionAnswered()

        assertTrue(viewModel.uiState.value.isComplete)
        assertEquals(1, watchZones.createCalls.size)
    }

    @Test
    fun `two answers complete the wizard once`() {
        val viewModel = aViewModelReadyToFinish(SubscriptionTier.PERSONAL)
        viewModel.requestNotificationPermission()

        viewModel.onNotificationPermissionAnswered()
        viewModel.onNotificationPermissionAnswered()
        viewModel.completeOnboarding()

        assertEquals(1, watchZones.createCalls.size)
        assertEquals(listOf(true), onboarding.setOnboardingCompleteCalls)
    }

    @Test
    fun `an answer that reaches a wizard with no zone does not complete it`() {
        val viewModel = OnboardingViewModel(FakePostcodeGeocoder(), watchZones, onboarding, SubscriptionTier.PERSONAL)

        viewModel.onNotificationPermissionAnswered()

        assertFalse(viewModel.uiState.value.isComplete)
        assertTrue(onboarding.setOnboardingCompleteCalls.isEmpty())
    }

    @Test
    fun `skipping completes the wizard`() {
        val viewModel = aViewModelReadyToFinish(SubscriptionTier.PERSONAL)

        viewModel.completeOnboarding()

        assertTrue(viewModel.uiState.value.isComplete)
    }
}
