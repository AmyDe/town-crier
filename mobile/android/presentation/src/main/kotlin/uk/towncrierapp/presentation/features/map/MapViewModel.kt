package uk.towncrierapp.presentation.features.map

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.applications.PlanningApplicationRepository
import uk.towncrierapp.domain.applications.SavedApplicationRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.map.MapCluster
import uk.towncrierapp.domain.map.MapPreferencesStore
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.map.zoomedInto
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneRepository
import uk.towncrierapp.presentation.features.SLOW_LOAD_DELAY_MILLIS
import uk.towncrierapp.presentation.features.SlowLoadTracker

/**
 * Drives the Map tab: server-side cluster rendering for the current
 * viewport, debounced camera-idle refetch, zone/status filtering, and tap
 * routing (single pin -> summary, splittable bubble -> client zoom-in,
 * stacked cell -> disambiguation list).
 */
public class MapViewModel(
    private val repository: PlanningApplicationRepository,
    private val watchZoneRepository: WatchZoneRepository,
    private val savedApplicationRepository: SavedApplicationRepository,
    private val mapPreferencesStore: MapPreferencesStore,
    private val debounceMillis: Long = DEBOUNCE_MILLIS,
    slowLoadDelayMillis: Long = SLOW_LOAD_DELAY_MILLIS,
) : ViewModel() {
    private val _uiState = MutableStateFlow(MapUiState())
    public val uiState: StateFlow<MapUiState> = _uiState.asStateFlow()

    private var loadJob: Job? = null

    private val slowLoad =
        SlowLoadTracker(viewModelScope, slowLoadDelayMillis) { isSlow ->
            _uiState.update { it.copy(loadHasBeenSlow = isSlow) }
        }

    private val clusters = ClusterFetcher(viewModelScope, repository, _uiState, slowLoad)

    /** Re-reads the zones and the pins, keeping the map and the area being looked at where nothing has changed. */
    public fun load() {
        if (loadJob?.isActive == true || clusters.isFetching) return
        val loadToken = slowLoad.begin()
        _uiState.update { it.copy(isLoading = it.selectedZone == null, error = null) }
        loadJob =
            viewModelScope.launch {
                try {
                    showZones(watchZoneRepository.zones(), loadToken)
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    _uiState.update {
                        it.copy(error = e.takeIf { _ -> it.selectedZone == null }, isLoading = false, hasLoaded = true)
                    }
                    slowLoad.end(loadToken)
                }
            }
    }

    /** Camera-idle events drive a ~250ms debounced refetch (coalescing to the latest viewport), never a per-frame fetch. */
    public fun onCameraIdle(
        viewport: MapViewport,
        rawZoom: Double,
    ) {
        clusters.fetch(viewport, MapViewport.clampZoom(rawZoom), debounceMillis)
    }

    /** Switches the active zone: persists the choice, clears the status filter (server/iOS parity), and refetches immediately — never debounced. */
    public fun selectZone(zone: WatchZone) {
        val (viewport, zoom) = MapViewport.initial(zone.centre, zone.radiusMetres)
        _uiState.update {
            it.copy(
                selectedZone = zone,
                selectedStatusFilter = null,
                clusters = emptyList(),
                isLoading = true,
                error = null,
                pendingCameraTarget = viewport,
            )
        }
        // Launched apart from the fetch, so that cancelling a fetch never takes the write down with it.
        viewModelScope.launch { mapPreferencesStore.writeLastSelectedZoneId(zone.id) }
        slowLoad.begin()
        clusters.fetch(viewport, zoom)
    }

    /** Applies a status filter chip by refetching the current viewport's clusters server-side (`status=`) — never by filtering a held set. */
    public fun applyStatusFilter(status: ApplicationStatus?) {
        val viewport = clusters.viewport
        val zoom = clusters.zoom
        val canFetch = viewport != null && zoom != null
        _uiState.update {
            it.copy(selectedStatusFilter = status, isLoading = canFetch && it.clusters.isEmpty(), error = null)
        }
        if (viewport != null && zoom != null) clusters.fetch(viewport, zoom)
    }

    /** Clears the one-shot [MapUiState.pendingCameraTarget] once the Screen has moved the camera. */
    public fun consumeCameraTarget() {
        _uiState.update { it.copy(pendingCameraTarget = null) }
    }

    /**
     * Routes a cluster tap: a stacked (unsplittable) cell opens the
     * disambiguation list (concurrent all-or-nothing point-reads); a
     * splittable bubble zooms in client-side with no server round-trip
     * (halves the current viewport's span, floored, matching iOS's exact
     * zoom-in math); a single-member cell point-reads and opens the summary
     * sheet.
     */
    public fun onClusterTapped(cluster: MapCluster) {
        when {
            cluster.isStacked -> {
                viewModelScope.launch {
                    pointReadAllOrNull(repository, cluster.members)?.let { applications ->
                        _uiState.update { it.copy(stackedApplications = applications) }
                    }
                }
            }

            cluster.isSingleMember -> {
                val member = cluster.member ?: return
                viewModelScope.launch {
                    pointReadOrNull(repository, member)?.let { application ->
                        _uiState.update { it.copy(selectedApplication = application) }
                        val isSaved = isApplicationSaved(savedApplicationRepository, application.id)
                        _uiState.update { it.copy(isSelectedApplicationSaved = isSaved) }
                    }
                }
            }

            else -> {
                val current = clusters.viewport ?: return
                _uiState.update { it.copy(pendingCameraTarget = current.zoomedInto(cluster.coordinate)) }
            }
        }
    }

    /** Handles a disambiguation-list row tap: closes the list and opens that application's summary. */
    public fun selectFromStack(application: PlanningApplication) {
        _uiState.update { it.copy(selectedApplication = application, stackedApplications = null) }
        viewModelScope.launch {
            val isSaved = isApplicationSaved(savedApplicationRepository, application.id)
            _uiState.update { it.copy(isSelectedApplicationSaved = isSaved) }
        }
    }

    /** Dismisses the disambiguation list without selecting a row. */
    public fun clearStack() {
        _uiState.update { it.copy(stackedApplications = null) }
    }

    /** Dismisses the summary sheet. */
    public fun clearSelection() {
        _uiState.update { it.copy(selectedApplication = null) }
    }

    /** Optimistically flips the selected application's saved state, reverting on failure — same pattern as `ApplicationDetailViewModel.toggleSave`. */
    @Suppress("SwallowedException")
    // Preserve current state on failure — the reverted isSelectedApplicationSaved IS the response to the error.
    public fun toggleSaveSelectedApplication() {
        val application = _uiState.value.selectedApplication ?: return
        val wasSaved = _uiState.value.isSelectedApplicationSaved
        _uiState.update { it.copy(isSelectedApplicationSaved = !wasSaved) }
        viewModelScope.launch {
            try {
                if (wasSaved) {
                    savedApplicationRepository.unsave(
                        application.id,
                    )
                } else {
                    savedApplicationRepository.save(application.id)
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                _uiState.update { it.copy(isSelectedApplicationSaved = wasSaved) }
            }
        }
    }

    private suspend fun showZones(
        zones: List<WatchZone>,
        loadToken: Int,
    ) {
        val previous = _uiState.value.selectedZone
        val selected =
            zones.firstOrNull { it.id == previous?.id } ?: resolveInitialZone(mapPreferencesStore, zones)
        if (selected == null) {
            clusters.forget()
            slowLoad.end(loadToken)
            _uiState.update { it.withoutZone(zones) }
            return
        }
        val isSameArea = previous?.hasSameAreaAs(selected) == true
        val lastViewport = clusters.viewport.takeIf { isSameArea }
        val lastZoom = clusters.zoom.takeIf { isSameArea }
        val (viewport, zoom) =
            if (lastViewport != null && lastZoom != null) {
                lastViewport to lastZoom
            } else {
                MapViewport.initial(selected.centre, selected.radiusMetres)
            }
        _uiState.update {
            val refreshed = it.copy(zones = zones, selectedZone = selected)
            when {
                previous == null || isSameArea -> {
                    refreshed
                }

                else -> {
                    refreshed.copy(
                        selectedStatusFilter = it.selectedStatusFilter.takeIf { _ -> previous.id == selected.id },
                        clusters = emptyList(),
                        isLoading = true,
                        pendingCameraTarget = viewport,
                    )
                }
            }
        }
        clusters.fetch(viewport, zoom)
    }

    private companion object {
        const val DEBOUNCE_MILLIS = 250L
    }
}

private fun WatchZone.hasSameAreaAs(other: WatchZone): Boolean =
    id == other.id && centre == other.centre && radiusMetres == other.radiusMetres && boundary == other.boundary

private fun MapUiState.withoutZone(zones: List<WatchZone>): MapUiState =
    copy(
        zones = zones,
        selectedZone = null,
        selectedStatusFilter = null,
        clusters = emptyList(),
        isLoading = false,
        hasLoaded = true,
    )

private suspend fun resolveInitialZone(
    mapPreferencesStore: MapPreferencesStore,
    zones: List<WatchZone>,
): WatchZone? {
    val savedId = mapPreferencesStore.readLastSelectedZoneId()
    return zones.firstOrNull { it.id == savedId } ?: zones.firstOrNull()
}

/** A transient point-read failure leaves the map untouched (`null`); the user can tap the pin again. */
@Suppress("SwallowedException")
private suspend fun pointReadOrNull(
    repository: PlanningApplicationRepository,
    member: PlanningApplicationId,
): PlanningApplication? =
    try {
        repository.detail(member.authority, member.name)
    } catch (e: CancellationException) {
        throw e
    } catch (e: DomainError) {
        null
    }

/**
 * Point-reads every carried member concurrently via [coroutineScope] +
 * [async]/[awaitAll]: structured concurrency means one failure cancels the
 * siblings still in flight and rethrows, which is exactly the all-or-nothing
 * contract this needs — any member failing returns `null` (no partial list
 * is ever published).
 */
@Suppress("SwallowedException")
private suspend fun pointReadAllOrNull(
    repository: PlanningApplicationRepository,
    members: List<PlanningApplicationId>,
): List<PlanningApplication>? =
    try {
        coroutineScope {
            members.map { member -> async { repository.detail(member.authority, member.name) } }.awaitAll()
        }
    } catch (e: CancellationException) {
        throw e
    } catch (e: DomainError) {
        null
    }

@Suppress("SwallowedException")
private suspend fun isApplicationSaved(
    savedApplicationRepository: SavedApplicationRepository,
    applicationId: PlanningApplicationId,
): Boolean =
    try {
        savedApplicationRepository.savedApplications().any { it.applicationUid == applicationId }
    } catch (e: CancellationException) {
        throw e
    } catch (e: DomainError) {
        false
    }
