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
import uk.towncrierapp.domain.map.MapCluster

/** The summary sheet and the stacked-cell list: which is open, and the open application's bookmark. */
internal class SummaryController(
    private val scope: CoroutineScope,
    private val repository: PlanningApplicationRepository,
    private val savedRepository: SavedApplicationRepository,
    private val state: MutableStateFlow<MapUiState>,
) {
    private var readJob: Job? = null
    private var savedJob: Job? = null

    fun open(cluster: MapCluster) {
        val member = cluster.member ?: return
        read(cluster) { select(repository.detail(member.authority, member.name)) }
    }

    // All or nothing: a partial list would misrepresent what is at the location.
    fun openStack(cluster: MapCluster) {
        read(cluster) {
            val applications =
                coroutineScope {
                    cluster.members.map { async { repository.detail(it.authority, it.name) } }.awaitAll()
                }
            state.update { it.copy(stackedApplications = applications) }
        }
    }

    private fun read(
        cluster: MapCluster,
        block: suspend () -> Unit,
    ) {
        readJob?.cancel()
        readJob =
            scope.launch {
                try {
                    block()
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    state.update { it.copy(tapFailure = TapFailure(cluster, e)) }
                }
            }
    }

    fun select(application: PlanningApplication) {
        state.update {
            it.copy(
                selectedApplication = application,
                stackedApplications = null,
                saveError = null,
                closedSaveFailure = null,
            )
        }
        savedJob?.cancel()
        savedJob =
            scope.launch {
                val ids = savedIds()
                state.update { it.copy(savedApplicationIds = ids) }
            }
    }

    fun dismiss() {
        readJob?.cancel()
        state.update { it.copy(selectedApplication = null, stackedApplications = null, saveError = null) }
    }

    fun toggleSaved() {
        val id = state.value.selectedApplication?.id ?: return
        val wasSaved = state.value.isSelectedApplicationSaved
        // A saved list still in flight predates this tap, so it must not overwrite it.
        savedJob?.cancel()
        setSaved(id, !wasSaved)
        state.update { it.copy(saveError = null) }
        changeSaved(id, wasSaved)
    }

    fun retryFailedSave() {
        val failure = state.value.closedSaveFailure ?: return
        setSaved(failure.applicationId, !failure.wasSaved)
        state.update { it.copy(closedSaveFailure = null) }
        changeSaved(failure.applicationId, failure.wasSaved)
    }

    private fun changeSaved(
        id: PlanningApplicationId,
        wasSaved: Boolean,
    ) {
        scope.launch {
            try {
                if (wasSaved) savedRepository.unsave(id) else savedRepository.save(id)
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                setSaved(id, wasSaved)
                // Only the sheet of the application that failed may report it, and the map if that has closed.
                state.update {
                    if (it.selectedApplication?.id == id) {
                        it.copy(saveError = e)
                    } else {
                        it.copy(closedSaveFailure = SaveFailure(id, wasSaved, e))
                    }
                }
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
