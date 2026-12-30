package uk.towncrierapp.presentation.session

import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.onboarding.FakeOnboardingRepository
import uk.towncrierapp.domain.profile.FakeUserProfileRepository
import uk.towncrierapp.domain.subscriptions.FakeSubscriptionTierCache
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.auth.AuthCoordinator
import uk.towncrierapp.presentation.auth.aResolver
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

@ExtendWith(MainDispatcherExtension::class)
class AccountViewModelPaywallTest {
    private val profiles = FakeUserProfileRepository()
    private var suppressed = 0

    // Lazy, so that the ViewModel starts after the test dispatcher is installed.
    private val sut by lazy {
        AccountViewModel(
            AuthCoordinator(
                aResolver(FakeAuthenticationService(), profiles, FakeSubscriptionTierCache()),
                FakeWatchZoneRepository(mutableListOf(aWatchZone())),
                FakeOnboardingRepository(),
            ),
            onPaywallOpened = { suppressed++ },
        )
    }

    private fun serverReads() = profiles.fetchProfileCalls.size

    @Test
    fun `opening the plans suppresses the review prompt`() {
        sut.openPaywall()

        assertTrue(sut.isPaywallOpen.value)
        assertEquals(1, suppressed)
    }

    @Test
    fun `closing the plans resolves the tier again`() {
        sut.openPaywall()
        val before = serverReads()

        sut.closePaywall()

        assertFalse(sut.isPaywallOpen.value)
        assertEquals(before + 1, serverReads())
    }

    @Test
    fun `every resume after the first resolves the tier again`() {
        sut.openPaywall()
        val before = serverReads()

        sut.onResume()
        assertEquals(before, serverReads())
        sut.onResume()

        assertEquals(before + 1, serverReads())
    }
}
