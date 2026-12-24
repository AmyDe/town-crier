package uk.towncrierapp.presentation.features.applicationlist

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.applications.ApplicationPage
import uk.towncrierapp.domain.applications.PlanningApplicationRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.presentation.features.SlowLoadTracker

/** Fetches the pages of the selection in [state] and writes them back to it. */
internal class ApplicationPager(
    private val scope: CoroutineScope,
    private val repository: PlanningApplicationRepository,
    private val state: MutableStateFlow<ApplicationListUiState>,
    private val slowLoad: SlowLoadTracker,
) {
    private var firstPageJob: Job? = null
    private var nextPageJob: Job? = null

    val isFetching: Boolean get() = firstPageJob?.isActive == true

    fun cancel() {
        firstPageJob?.cancel()
        cancelNextPage()
    }

    /** Ends the slow-load report of a first page that was cancelled and will not be fetched again. */
    fun settle() {
        if (!isFetching) slowLoad.abandon()
    }

    fun cancelNextPage() {
        nextPageJob?.cancel()
        state.update { it.copy(isLoadingMore = false) }
    }

    /** Supersedes any first page in flight. [keepsLaterPages] is for a reload of the same selection. */
    fun fetchFirstPage(keepsLaterPages: Boolean = false) {
        firstPageJob?.cancel()
        if (!keepsLaterPages) cancelNextPage()
        val selection = state.value
        val zoneId = selection.selectedZoneId ?: return
        val loadToken = slowLoad.begin()
        state.update { it.copy(isLoading = true, error = null) }
        firstPageJob =
            scope.launch {
                try {
                    show(repository.applications(zoneId, selection.sort, selection.filter), keepsLaterPages)
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    state.update { it.copy(isLoading = false, isRefreshing = false, hasLoaded = false, error = e) }
                }
                slowLoad.end(loadToken)
            }
    }

    fun loadNextPage() {
        val selection = state.value
        val zoneId = selection.selectedZoneId ?: return
        val cursor = selection.nextCursor ?: return
        if (selection.isLoadingMore) return
        state.update { it.copy(isLoadingMore = true, nextPageError = null) }
        nextPageJob =
            scope.launch {
                try {
                    val page = repository.applications(zoneId, selection.sort, selection.filter, cursor)
                    state.update {
                        it.copy(
                            applications = (it.applications + page.applications).distinctBy { row -> row.id },
                            nextCursor = page.nextCursor,
                            isLoadingMore = false,
                        )
                    }
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    state.update { it.copy(isLoadingMore = false, nextPageError = e) }
                }
            }
    }

    // An unchanged first page keeps the pages after it, so a reload doesn't throw the reader back up the list.
    private fun show(
        page: ApplicationPage,
        keepsLaterPages: Boolean,
    ) {
        val fresh = page.applications.distinctBy { it.id }
        val loaded = state.value.applications
        val isSameHead = loaded.size > fresh.size && loaded.take(fresh.size).map { it.id } == fresh.map { it.id }
        val keeps = keepsLaterPages && isSameHead
        if (!keeps) cancelNextPage()
        state.update {
            val refreshed = it.copy(isLoading = false, isRefreshing = false, hasLoaded = true)
            if (keeps) {
                refreshed.copy(applications = fresh + it.applications.drop(fresh.size))
            } else {
                refreshed.copy(applications = fresh, nextCursor = page.nextCursor, nextPageError = null)
            }
        }
    }
}
