package uk.towncrierapp.presentation.features.watchzones

import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.FakePostcodeGeocoder
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.FakeWorkTagCatalogRepository
import uk.towncrierapp.domain.watchzones.aCoordinate
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * `save()` outcome routing: success completes the save; a quota 403
 * (`InsufficientEntitlement`) shows the upsell and leaves
 * `error` unset; any other failure sets the inline error and leaves the
 * editor open.
 */
@ExtendWith(MainDispatcherExtension::class)
class WatchZoneEditorViewModelSaveOutcomeTest {
    private fun geocodedViewModel(
        repository: FakeWatchZoneRepository = FakeWatchZoneRepository(),
        onPlanRefusal: () -> Unit = {},
    ): WatchZoneEditorViewModel {
        val geocoder = FakePostcodeGeocoder(Result.success(aCoordinate()))
        val viewModel =
            WatchZoneEditorViewModel(
                geocoder,
                repository,
                MutableStateFlow(SubscriptionTier.FREE),
                catalogRepository = FakeWorkTagCatalogRepository(),
                onPlanRefusal = onPlanRefusal,
            )
        viewModel.updateName("Home")
        viewModel.updatePostcode("CB1 2AD")
        viewModel.submitPostcode()
        return viewModel
    }

    @Test
    fun `a successful create completes the save and clears any error`() {
        val repository = FakeWatchZoneRepository()
        val viewModel = geocodedViewModel(repository)

        viewModel.save()

        val state = viewModel.uiState.value
        assertTrue(state.saveCompleted)
        assertNull(state.error)
        assertEquals(1, repository.createCalls.size)
    }

    @Test
    fun `a save refused for the plan is reported each time, and opening the alert upsell is not`() {
        var reports = 0
        val repository =
            FakeWatchZoneRepository().apply { createFailWith = DomainError.InsufficientEntitlement("personal") }
        val viewModel = geocodedViewModel(repository, onPlanRefusal = { reports++ })

        viewModel.requestInstantAlertUpgrade()
        assertEquals(0, reports)

        viewModel.save()
        assertEquals(1, reports)

        repository.createFailWith = DomainError.InsufficientEntitlement("pro")
        viewModel.save()
        assertEquals(2, reports)
    }

    @Test
    fun `a refused custom shape on create shows its own upsell, not the zone limit, and keeps the input`() {
        var reports = 0
        val repository =
            FakeWatchZoneRepository().apply { createFailWith = DomainError.CustomShapeRequiresPaidPlan }
        val viewModel = geocodedViewModel(repository, onPlanRefusal = { reports++ })

        viewModel.save()

        val state = viewModel.uiState.value
        assertEquals(EditorUpsell.CUSTOM_SHAPE, state.upsell)
        assertEquals("Home", state.name)
        assertFalse(state.saveCompleted)
        assertNull(state.error)
        assertEquals(1, reports)
    }

    @Test
    fun `a quota 403 on create shows the upsell and keeps the editor and its input`() {
        val repository =
            FakeWatchZoneRepository().apply { createFailWith = DomainError.InsufficientEntitlement("personal") }
        val viewModel = geocodedViewModel(repository)

        viewModel.save()

        val state = viewModel.uiState.value
        assertEquals(EditorUpsell.ZONE_QUOTA, state.upsell)
        assertEquals("Home", state.name)
        assertFalse(state.saveCompleted)
        assertNull(state.error)

        viewModel.dismissUpsell()

        assertNull(viewModel.uiState.value.upsell)
    }

    @Test
    fun `any other failure sets the banner error and shows no upsell`() {
        val repository = FakeWatchZoneRepository().apply { createFailWith = DomainError.NetworkUnavailable }
        val viewModel = geocodedViewModel(repository)

        viewModel.save()

        val state = viewModel.uiState.value
        assertEquals(DomainError.NetworkUnavailable, state.bannerError)
        assertNull(state.upsell)
        assertFalse(state.saveCompleted)
    }

    @Test
    fun `editing an existing zone calls update, not create`() {
        val zone = aWatchZone()
        val repository = FakeWatchZoneRepository(mutableListOf(zone))
        val geocoder = FakePostcodeGeocoder(Result.success(aCoordinate()))
        val viewModel =
            WatchZoneEditorViewModel(
                geocoder,
                repository,
                MutableStateFlow(SubscriptionTier.PRO),
                editingZone = zone,
                catalogRepository = FakeWorkTagCatalogRepository(),
            )

        viewModel.save()

        assertEquals(1, repository.updateCalls.size)
        assertTrue(repository.createCalls.isEmpty())
    }

    @Test
    fun `a second save that fails the same way counts as a new failure`() {
        val repository = FakeWatchZoneRepository().apply { createFailWith = DomainError.NetworkUnavailable }
        val viewModel = geocodedViewModel(repository)
        viewModel.save()
        val first = viewModel.uiState.value.failureCount

        viewModel.save()

        assertEquals(DomainError.NetworkUnavailable, viewModel.uiState.value.bannerError)
        assertEquals(first + 1, viewModel.uiState.value.failureCount)
    }
}
