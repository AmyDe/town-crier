package uk.towncrierapp.presentation.features.map

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.applications.PlanningApplicationRepository
import uk.towncrierapp.domain.applications.SavedApplicationRepository
import uk.towncrierapp.domain.auth.DomainError

/** The summary sheet and the stacked-cell list: which is open, and the open application's bookmark. */
internal class SummaryController(
    private val scope: CoroutineScope,
    private val repository: PlanningApplicationRepository,
    private val savedRepository: SavedApplicationRepository,
    private val state: MutableStateFlow<MapUiState>,
) {
    private var readJob: Job? = null
    private var savedJob: Job? = null

    // A failed point read leaves the map as it was; the user can tap the pin again.
    @Suppress("SwallowedException")
    fun open(member: PlanningApplicationId) {
        readJob?.cancel()
        readJob =
            scope.launch {
                try {
                    select(repository.detail(member.authority, member.name))
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    return@launch
                }
            }
    }

    // All or nothing: a partial list would misrepresent what is at the location.
    @Suppress("SwallowedException")
    fun openStack(members: List<PlanningApplicationId>) {
        readJob?.cancel()
        readJob =
            scope.launch {
                try {
                    val applications =
                        coroutineScope {
                            members.map { async { repository.detail(it.authority, it.name) } }.awaitAll()
                        }
                    state.update { it.copy(stackedApplications = applications) }
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    return@launch
                }
            }
    }

    fun select(application: PlanningApplication) {
        state.update { it.copy(selectedApplication = application, stackedApplications = null) }
        savedJob?.cancel()
        savedJob =
            scope.launch {
                val ids = savedIds()
                state.update { it.copy(savedApplicationIds = ids) }
            }
    }

    fun clearSelection() {
        state.update { it.copy(selectedApplication = null) }
    }

    fun clearStack() {
        state.update { it.copy(stackedApplications = null) }
    }

    @Suppress("SwallowedException")
    // Reverting the bookmark is the response to the failure.
    fun toggleSaved() {
        val id = state.value.selectedApplication?.id ?: return
        val wasSaved = state.value.isSelectedApplicationSaved
        // A saved list still in flight predates this tap, so it must not overwrite it.
        savedJob?.cancel()
        setSaved(id, !wasSaved)
        scope.launch {
            try {
                if (wasSaved) savedRepository.unsave(id) else savedRepository.save(id)
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                setSaved(id, wasSaved)
            }
        }
    }

    private fun setSaved(
        id: PlanningApplicationId,
        isSaved: Boolean,
    ) {
        state.update {
            it.copy(savedApplicationIds = if (isSaved) it.savedApplicationIds + id else it.savedApplicationIds - id)
        }
    }

    @Suppress("SwallowedException")
    private suspend fun savedIds(): Set<PlanningApplicationId> =
        try {
            savedRepository.savedApplications().mapTo(mutableSetOf()) { it.applicationUid }
        } catch (e: CancellationException) {
            throw e
        } catch (e: DomainError) {
            emptySet()
        }
}
