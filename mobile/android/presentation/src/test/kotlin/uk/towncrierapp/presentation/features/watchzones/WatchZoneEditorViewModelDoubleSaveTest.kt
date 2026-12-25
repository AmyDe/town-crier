package uk.towncrierapp.presentation.features.watchzones

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.jupiter.api.extension.RegisterExtension
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.FakePostcodeGeocoder
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.FakeWorkTagCatalogRepository
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.aCoordinate
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

internal class WatchZoneEditorViewModelDoubleSaveTest {
    @JvmField
    @RegisterExtension
    val mainDispatcher = MainDispatcherExtension()

    private val gate = CompletableDeferred<Unit>()
    private val repository = FakeWatchZoneRepository().apply { beforeWrite = { gate.await() } }

    private fun viewModel(editing: WatchZone? = null): WatchZoneEditorViewModel =
        WatchZoneEditorViewModel(
            FakePostcodeGeocoder(Result.success(aCoordinate())),
            repository,
            MutableStateFlow(SubscriptionTier.FREE),
            editingZone = editing,
            catalogRepository = FakeWorkTagCatalogRepository(),
        )

    private fun newZoneViewModel(): WatchZoneEditorViewModel =
        viewModel().apply {
            updateName("Home")
            updatePostcode("CB1 2AD")
            submitPostcode()
        }

    @Test
    fun `a second save while the first is in flight creates one zone`() {
        val viewModel = newZoneViewModel()

        viewModel.save()
        viewModel.save()

        assertEquals(1, repository.createCalls.size)
        assertTrue(viewModel.uiState.value.isSaving)
        assertFalse(viewModel.uiState.value.isLoading)
    }

    @Test
    fun `a save after a successful one sends nothing, even once the dismissal is consumed`() {
        val viewModel = newZoneViewModel()

        viewModel.save()
        gate.complete(Unit)
        viewModel.consumeSaveCompleted()
        viewModel.save()

        assertEquals(1, repository.createCalls.size)
    }

    @Test
    fun `a failed save can be sent again`() {
        repository.createFailWith = DomainError.NetworkUnavailable
        gate.complete(Unit)
        val viewModel = newZoneViewModel()

        viewModel.save()
        assertFalse(viewModel.uiState.value.isSaving)
        viewModel.save()

        assertEquals(2, repository.createCalls.size)
    }

    @Test
    fun `a save refused for out of date work tags can be sent again`() {
        repository.createFailWith = DomainError.WorkTagsOutOfDate
        gate.complete(Unit)
        val viewModel = newZoneViewModel()

        viewModel.save()
        assertFalse(viewModel.uiState.value.isSaving)
        viewModel.save()

        assertEquals(2, repository.createCalls.size)
    }

    @Test
    fun `a second save of an edit while the first is in flight updates once`() {
        val viewModel = viewModel(editing = aWatchZone())
        viewModel.updateName("Work")

        viewModel.save()
        viewModel.save()

        assertEquals(1, repository.updateCalls.size)
    }
}
