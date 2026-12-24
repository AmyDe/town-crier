package uk.towncrierapp.presentation.features.applicationlist

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.applications.ApplicationCacheStore
import uk.towncrierapp.domain.applications.ApplicationFilter
import uk.towncrierapp.domain.applications.ApplicationListPreferencesStore
import uk.towncrierapp.domain.applications.ApplicationSortOrder
import uk.towncrierapp.domain.applications.NotificationStateRepository
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.domain.watchzones.WatchZoneRepository
import uk.towncrierapp.presentation.features.SLOW_LOAD_DELAY_MILLIS
import uk.towncrierapp.presentation.features.SlowLoadTracker

public class ApplicationListViewModel(
    private val applicationRepository: PlanningApplicationRepository,
    private val watchZoneRepository: WatchZoneRepository,
    private val notificationStateRepository: NotificationStateRepository,
    private val applicationCacheStore: ApplicationCacheStore,
    private val preferencesStore: ApplicationListPreferencesStore,
    slowLoadDelayMillis: Long = SLOW_LOAD_DELAY_MILLIS,
) : ViewModel() {
    private val _uiState = MutableStateFlow(ApplicationListUiState())
    public val uiState: StateFlow<ApplicationListUiState> = _uiState.asStateFlow()

    private var zonesJob: Job? = null
    private var hasSort = false
    private val pager =
        ApplicationPager(
            viewModelScope,
            applicationRepository,
            _uiState,
            SlowLoadTracker(viewModelScope, slowLoadDelayMillis) { isSlow ->
                _uiState.update { it.copy(loadHasBeenSlow = isSlow) }
            },
        )

    /** Re-reads the zones and the first page, keeping what is on screen until they arrive. */
    public fun load() {
        if (zonesJob?.isActive == true || pager.isFetching) return
        reload(keepsLaterPages = true)
    }

    /** The reader's own request for fresh data: supersedes any load in flight and drops later pages. */
    public fun refresh() {
        if (_uiState.value.isRefreshing) return
        zonesJob?.cancel()
        pager.cancel()
        _uiState.update { it.copy(isRefreshing = true) }
        reload(keepsLaterPages = false)
    }

    public fun selectZone(zoneId: WatchZoneId) {
        viewModelScope.launch { preferencesStore.writeLastSelectedZoneId(zoneId) }
        _uiState.update { it.withoutRows().copy(selectedZoneId = zoneId, filter = ApplicationFilter.All) }
        pager.fetchFirstPage()
    }

    public fun selectSort(sort: ApplicationSortOrder) {
        viewModelScope.launch { preferencesStore.writeSort(sort) }
        hasSort = true
        _uiState.update { it.reselected { copy(sort = sort) } }
        pager.fetchFirstPage()
    }

    public fun selectFilter(filter: ApplicationFilter) {
        if (filter == _uiState.value.filter) return
        _uiState.update { it.reselected { copy(filter = filter) } }
        pager.fetchFirstPage()
    }

    /** Called by the Screen for each composed row index; prefetches the next page once within [PREFETCH_THRESHOLD] rows of the end. */
    public fun onItemVisible(index: Int) {
        val state = _uiState.value
        if (state.nextPageError == null && index >= state.applications.size - PREFETCH_THRESHOLD) {
            pager.loadNextPage()
        }
    }

    public fun retryNextPage() {
        pager.loadNextPage()
    }

    /**
     * Optimistically clears [application]'s unread state, then fires-and-forgets the mark-read request;
     * a failed sync is deliberately silent.
     */
    @Suppress("SwallowedException")
    public fun markAsRead(application: PlanningApplication) {
        if (application.latestUnreadEvent == null) return
        _uiState.update { state ->
            state.copy(
                applications =
                    state.applications.map { row ->
                        if (row.id == application.id) row.copy(latestUnreadEvent = null) else row
                    },
            )
        }
        viewModelScope.launch {
            try {
                notificationStateRepository.markRead(listOf(application.id))
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                // Swallowed — see the function doc.
            }
        }
    }

    /** Marks every application read server-side, invalidates every zone's offline cache, then refetches the active zone. */
    public fun markAllRead() {
        viewModelScope.launch {
            try {
                notificationStateRepository.markAllRead()
                applicationCacheStore.invalidateAll()
                pager.fetchFirstPage()
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                _uiState.update { it.copy(error = e) }
            }
        }
    }

    private fun reload(keepsLaterPages: Boolean) {
        _uiState.update { it.copy(isLoading = true, error = null) }
        zonesJob =
            viewModelScope.launch {
                try {
                    val zones = watchZoneRepository.zones()
                    val persistedZoneId = preferencesStore.readLastSelectedZoneId()
                    if (!hasSort) {
                        val stored = preferencesStore.readSort() ?: ApplicationSortOrder.DEFAULT
                        // A sort picked during the read wins: its own write may not have landed yet.
                        if (!hasSort) _uiState.update { it.copy(sort = stored) }
                        hasSort = true
                    }
                    val current = _uiState.value.selectedZoneId
                    val selected =
                        listOfNotNull(current, persistedZoneId).firstOrNull { id -> zones.any { it.id == id } }
                            ?: zones.firstOrNull()?.id
                    if (selected != current) {
                        pager.cancel()
                        _uiState.update { it.withoutRows().copy(filter = ApplicationFilter.All) }
                    }
                    _uiState.update { it.copy(zones = zones, selectedZoneId = selected) }
                    if (selected == null) {
                        _uiState.update { it.copy(isLoading = false, isRefreshing = false) }
                    } else {
                        pager.fetchFirstPage(keepsLaterPages)
                    }
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    _uiState.update { it.copy(isLoading = false, isRefreshing = false, error = e) }
                }
            }
    }

    public companion object {
        public const val PREFETCH_THRESHOLD: Int = 10
    }
}

private fun ApplicationListUiState.withoutRows(): ApplicationListUiState =
    copy(
        applications = emptyList(),
        nextCursor = null,
        nextPageError = null,
        isLoading = true,
        error = null,
    )

// With no zone there is nothing to fetch, so whatever the screen shows about loading must stay.
private fun ApplicationListUiState.reselected(
    change: ApplicationListUiState.() -> ApplicationListUiState,
): ApplicationListUiState = if (selectedZoneId == null) change() else withoutRows().change()
