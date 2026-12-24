package uk.towncrierapp.presentation.features.saved

import kotlinx.coroutines.CompletableDeferred
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.FakeSavedApplicationRepository
import uk.towncrierapp.domain.applications.aSavedApplication
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.features.ScreenPhase
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

@ExtendWith(MainDispatcherExtension::class)
class SavedListViewModelFreshnessTest {
    private val repository = FakeSavedApplicationRepository(mutableListOf(aSavedApplication()))
    private val sut = SavedListViewModel(repository)

    @Test
    fun `a screen that has not loaded yet is loading, not empty`() {
        assertEquals(ScreenPhase.Loading, sut.uiState.value.phase)
    }

    @Test
    fun `an offline first load is only an error, not also an empty list`() {
        repository.savedApplicationsFailWith = DomainError.NetworkUnavailable

        sut.load()

        assertEquals(ScreenPhase.Failed(DomainError.NetworkUnavailable), sut.uiState.value.phase)
    }

    @Test
    fun `each load fetches again, so a removal elsewhere is seen`() {
        sut.load()
        repository.stored.clear()

        sut.load()

        assertEquals(ScreenPhase.Empty, sut.uiState.value.phase)
    }

    @Test
    fun `a reload keeps the rows while it runs and does not overlap itself`() {
        sut.load()
        repository.beforeSavedApplications = { CompletableDeferred<Unit>().await() }

        sut.load()
        sut.load()

        assertEquals(ScreenPhase.Content, sut.uiState.value.phase)
        assertEquals(2, repository.savedApplicationsCallCount)
    }

    @Test
    fun `a failed reload keeps the rows and reports the error beside them`() {
        sut.load()
        repository.savedApplicationsFailWith = DomainError.NetworkUnavailable

        sut.load()

        assertEquals(ScreenPhase.Content, sut.uiState.value.phase)
        assertEquals(DomainError.NetworkUnavailable, sut.uiState.value.error)
    }

    @Test
    fun `pull to refresh shows that it is refreshing until it finishes`() {
        sut.load()
        val gate = CompletableDeferred<Unit>()
        repository.beforeSavedApplications = { gate.await() }

        sut.refresh()
        assertTrue(sut.uiState.value.isRefreshing)
        gate.complete(Unit)

        assertFalse(sut.uiState.value.isRefreshing)
    }

    @Test
    fun `a retry clears the error`() {
        repository.savedApplicationsFailWith = DomainError.NetworkUnavailable
        sut.load()
        repository.savedApplicationsFailWith = null

        sut.load()

        assertEquals(null, sut.uiState.value.error)
        assertEquals(ScreenPhase.Content, sut.uiState.value.phase)
    }

    @Test
    fun `pull to refresh on an empty list keeps the empty state`() {
        repository.stored.clear()
        sut.load()
        val gate = CompletableDeferred<Unit>()
        repository.beforeSavedApplications = { gate.await() }

        sut.refresh()

        assertEquals(ScreenPhase.Empty, sut.uiState.value.phase)
        assertTrue(sut.uiState.value.isRefreshing)
    }

    @Test
    fun `a status filter with no matches says so, not that nothing is saved`() {
        sut.load()
        assertEquals(SavedListEmptyState.NothingSaved, sut.uiState.value.emptyState)

        sut.selectFilter(ApplicationStatus.Appealed)

        assertEquals(emptyList(), sut.uiState.value.displayed)
        assertEquals(SavedListEmptyState.NoMatches, sut.uiState.value.emptyState)
    }

    @Test
    fun `a retry after a failed read of an empty list is loading, not empty again`() {
        repository.stored.clear()
        sut.load()
        repository.savedApplicationsFailWith = DomainError.NetworkUnavailable
        sut.load()
        repository.savedApplicationsFailWith = null
        repository.beforeSavedApplications = { CompletableDeferred<Unit>().await() }

        sut.load()

        assertEquals(ScreenPhase.Loading, sut.uiState.value.phase)
    }
}
