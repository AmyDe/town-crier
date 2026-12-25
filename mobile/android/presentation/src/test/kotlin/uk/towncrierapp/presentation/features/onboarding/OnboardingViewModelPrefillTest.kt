package uk.towncrierapp.presentation.features.onboarding

import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.anonymous.FakeAnonymousAreaRepository
import uk.towncrierapp.domain.anonymous.anAnonymousArea
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.onboarding.FakeOnboardingRepository
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.FakePostcodeGeocoder
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.features.watchzones.WatchZoneShapeEvent
import kotlin.test.assertEquals
import kotlin.test.assertNull

@ExtendWith(MainDispatcherExtension::class)
class OnboardingViewModelPrefillTest {
    private val area = anAnonymousArea(name = "Allotment", postcode = "CB1 2AD", radiusMetres = 1_500.0)
    private val areas = FakeAnonymousAreaRepository(area)
    private val zones = FakeWatchZoneRepository()
    private val geocoder = FakePostcodeGeocoder(Result.success(area.centre))
    private val elsewhere = Coordinate(51.5, -0.1)

    private fun viewModel(tier: SubscriptionTier = SubscriptionTier.FREE) =
        OnboardingViewModel(
            geocoder,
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

    private fun OnboardingViewModel.backAndSubmit(
        postcode: String,
        location: Coordinate,
    ) {
        geocoder.geocodeResult = Result.success(location)
        back()
        updatePostcode(postcode)
        submitPostcode()
    }

    @Test
    fun `another postcode drops the area's name and keeps the area`() =
        runTest {
            val sut = viewModel()
            sut.backAndSubmit("SW1A 1AA", elsewhere)
            sut.confirmRadius()

            sut.completeOnboarding()

            val created = zones.createCalls.single()
            assertEquals("SW1A 1AA", created.name)
            assertEquals(elsewhere, created.centre)
            assertEquals(area, areas.current)
        }

    @Test
    fun `the same postcode entered again keeps the name`() =
        runTest {
            val sut = viewModel()
            sut.backAndSubmit("CB1 2AD", area.centre)
            sut.confirmRadius()

            sut.completeOnboarding()

            assertEquals("Allotment", zones.createCalls.single().name)
            assertNull(areas.current)
        }

    @Test
    fun `a changed radius is still the stored area`() =
        runTest {
            val sut = viewModel()
            sut.updateRadius(800f)
            sut.confirmRadius()

            sut.completeOnboarding()

            assertEquals("Allotment", zones.createCalls.single().name)
            assertNull(areas.current)
        }

    @Test
    fun `a boundary drawn from the area is still the stored area`() =
        runTest {
            val sut = viewModel(SubscriptionTier.PERSONAL)
            sut.drawBoundary()

            sut.completeOnboarding()

            assertEquals("Allotment", zones.createCalls.single().name)
            assertNull(areas.current)
        }

    @Test
    fun `a boundary drawn from another postcode leaves the area`() =
        runTest {
            val sut = viewModel(SubscriptionTier.PERSONAL)
            sut.backAndSubmit("SW1A 1AA", elsewhere)
            sut.drawBoundary()

            sut.completeOnboarding()

            assertEquals("SW1A 1AA", zones.createCalls.single().name)
            assertEquals(area, areas.current)
        }

    @Test
    fun `a wizard rebuilt after process death starts from the stored area again`() =
        runTest {
            viewModel().backAndSubmit("SW1A 1AA", elsewhere)

            val restored = viewModel()
            restored.confirmRadius()
            restored.completeOnboarding()

            val created = zones.createCalls.single()
            assertEquals("Allotment", created.name)
            assertEquals(area.centre, created.centre)
            assertNull(areas.current)
        }

    private fun OnboardingViewModel.drawBoundary() {
        selectCustomShape()
        listOf(Coordinate(51.50, -0.10), Coordinate(51.51, -0.09), Coordinate(51.50, -0.09))
            .forEach { onShapeEvent(WatchZoneShapeEvent.VertexAdded(it)) }
        confirmBoundary()
    }
}
