package uk.towncrierapp.presentation.features.onboarding

import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.anonymous.FakeAnonymousAreaRepository
import uk.towncrierapp.domain.anonymous.anAnonymousArea
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.onboarding.FakeOnboardingRepository
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.FakePostcodeGeocoder
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertNull

@ExtendWith(MainDispatcherExtension::class)
class OnboardingViewModelPrefillTest {
    private val area = anAnonymousArea(name = "Allotment", postcode = "CB1 2AD", radiusMetres = 1_500.0)
    private val areas = FakeAnonymousAreaRepository(area)
    private val zones = FakeWatchZoneRepository()

    private fun viewModel(tier: SubscriptionTier = SubscriptionTier.FREE) =
        OnboardingViewModel(
            FakePostcodeGeocoder(),
            zones,
            FakeOnboardingRepository(),
            tier,
            prefill = area,
            areas = areas,
        )

    @Test
    fun `a stored area starts the wizard at the radius step`() {
        val state = viewModel().uiState.value

        assertEquals(OnboardingStep.Radius, state.step)
        assertEquals("CB1 2AD", state.postcodeInput)
        assertEquals(area.centre, state.geocodedCoordinate)
        assertEquals(1_500f, state.radiusMetres)
    }

    @Test
    fun `a radius over the tier's limit is brought down to it`() {
        val wide = anAnonymousArea(radiusMetres = 5_000.0)
        val sut =
            OnboardingViewModel(
                FakePostcodeGeocoder(),
                zones,
                FakeOnboardingRepository(),
                SubscriptionTier.FREE,
                prefill = wide,
                areas = areas,
            )

        assertEquals(sut.uiState.value.maxRadiusMetres, sut.uiState.value.radiusMetres)
    }

    @Test
    fun `nothing is sent until the user finishes the wizard`() {
        val sut = viewModel()

        sut.confirmRadius()

        assertEquals(emptyList(), zones.createCalls)
        assertEquals(area, areas.current)
    }

    @Test
    fun `the zone keeps the area's name, and the area goes once the zone exists`() =
        runTest {
            val sut = viewModel()
            sut.confirmRadius()

            sut.completeOnboarding()

            val created = zones.createCalls.single()
            assertEquals("Allotment", created.name)
            assertEquals(area.centre, created.centre)
            assertEquals(1_500.0, created.radiusMetres)
            assertNull(areas.current)
        }

    @Test
    fun `the area stays if the zone could not be saved`() =
        runTest {
            zones.createFailWith = DomainError.NetworkUnavailable
            val sut = viewModel()
            sut.confirmRadius()

            sut.completeOnboarding()

            assertEquals(area, areas.current)
            assertEquals(true, sut.uiState.value.isComplete)
        }
}
