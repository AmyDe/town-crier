package uk.towncrierapp.presentation.features.map

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationRepository
import uk.towncrierapp.domain.applications.SavedApplicationRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.map.MapCluster
import uk.towncrierapp.domain.map.MapPreferencesStore
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.map.zoom
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneRepository
import uk.towncrierapp.presentation.features.SLOW_LOAD_DELAY_MILLIS
import uk.towncrierapp.presentation.features.SlowLoadTracker

/** Drives the Map tab: the clusters in view, the zone and status chips, and what a tap on a pin or bubble does. */
@Suppress("TooManyFunctions") // One per screen event; the controllers do the work.
public class MapViewModel(
    repository: PlanningApplicationRepository,
    private val watchZoneRepository: WatchZoneRepository,
    savedApplicationRepository: SavedApplicationRepository,
    private val mapPreferencesStore: MapPreferencesStore,
    private val debounceMillis: Long = DEBOUNCE_MILLIS,
    slowLoadDelayMillis: Long = SLOW_LOAD_DELAY_MILLIS,
    private val framingGraceMillis: Long = FRAMING_GRACE_MILLIS,
) : ViewModel() {
    private val _uiState = MutableStateFlow(MapUiState())
    public val uiState: StateFlow<MapUiState> = _uiState.asStateFlow()

    private var loadJob: Job? = null

    private val slowLoad =
        SlowLoadTracker(viewModelScope, slowLoadDelayMillis) { isSlow ->
            _uiState.update { it.copy(loadHasBeenSlow = isSlow) }
        }

    private val clusters = ClusterFetcher(viewModelScope, repository, _uiState, slowLoad, framingGraceMillis)
    private val summary = SummaryController(viewModelScope, repository, savedApplicationRepository, _uiState)

    /** Re-reads the zones and the pins, keeping the map and the area being looked at where nothing has changed. */
    public fun load() {
        if (!clusters.isFetching) readZones()
    }

    private fun readZones() {
        if (loadJob?.isActive == true) return
        val loadToken = slowLoad.begin()
        // Without a zone this is the first load starting again, and only then is its error cleared.
        _uiState.update {
            val hasZone = it.selectedZone != null
            it.copy(
                isLoading = !hasZone,
                zonesError = it.zonesError.takeIf { _ -> hasZone },
                pinsError = it.pinsError.takeIf { _ -> hasZone },
            )
        }
        loadJob =
            viewModelScope.launch {
                try {
                    val zones = watchZoneRepository.zones()
                    val previousId = _uiState.value.selectedZone?.id
                    val selected =
                        zones.firstOrNull { it.id == previousId } ?: resolveInitialZone(mapPreferencesStore, zones)
                    clusters.showZones(zones, selected, loadToken)
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    _uiState.update { it.copy(zonesError = e, isLoading = false, hasLoaded = true) }
                    slowLoad.end(loadToken)
                }
            }
    }

    /** Reads again what failed: the zones, which brings their pins with them, or else only the pins. */
    public fun retry() {
        val state = _uiState.value
        // Not load(), which stands aside while pins are on their way.
        if (state.zonesError != null) readZones() else applyStatusFilter(state.selectedStatusFilter)
    }

    /** A settled camera: refetches what is visible, coalescing a flurry of moves into one fetch. */
    public fun onCameraIdle(viewport: MapViewport) {
        clusters.fetchVisible(viewport, viewport.zoom, debounceMillis)
    }

    /** Switches the active zone: persists the choice, clears the status filter, and fetches its pins. */
    public fun selectZone(zone: WatchZone) {
        _uiState.update {
            it.copy(
                selectedZone = zone,
                selectedStatusFilter = null,
                clusters = emptyList(),
                isLoading = true,
                pinsError = null,
                tapFailure = null,
                closedSaveFailure = null,
            )
        }
        // Launched apart from the fetch, so that cancelling a fetch never takes the write down with it.
        viewModelScope.launch { mapPreferencesStore.writeLastSelectedZoneId(zone.id) }
        slowLoad.begin()
        clusters.fetchFraming(zone, framingGraceMillis)
    }

    /** Refetches the visible area with the chip's status; pins are never filtered on the device. */
    public fun applyStatusFilter(status: ApplicationStatus?) {
        val viewport = clusters.viewport
        val zoom = clusters.zoom
        val canFetch = viewport != null && zoom != null
        _uiState.update {
            it.copy(selectedStatusFilter = status, isLoading = canFetch && it.clusters.isEmpty(), pinsError = null)
        }
        if (viewport != null && zoom != null) clusters.fetch(viewport, zoom)
    }

    /**
     * A stacked cell opens its list and a single pin its summary. Any other bubble sets [MapUiState.zoomTarget].
     */
    public fun onClusterTapped(cluster: MapCluster) {
        _uiState.update { it.copy(tapFailure = null, closedSaveFailure = null) }
        when {
            cluster.isStacked -> summary.openStack(cluster)
            cluster.isSingleMember -> summary.open(cluster)
            else -> _uiState.update { it.copy(zoomTarget = cluster.coordinate) }
        }
    }

    /** Clears [MapUiState.zoomTarget] once the map has moved. */
    public fun consumeZoomTarget() {
        _uiState.update { it.copy(zoomTarget = null) }
    }

    /** Handles a disambiguation-list row tap: closes the list and opens that application's summary. */
    public fun selectFromStack(application: PlanningApplication) {
        summary.select(application)
    }

    /** Closes whichever sheet is open: the summary or the list of stacked applications. */
    public fun dismissSheet() {
        summary.dismiss()
    }

    /** Closes the summary and returns its application, for the detail screen to open. */
    public fun takeSelectionForDetail(): PlanningApplication? =
        _uiState.value.selectedApplication.also { summary.dismiss() }

    /** Makes the change behind [MapUiState.closedSaveFailure] again. */
    public fun retryFailedSave() {
        summary.retryFailedSave()
    }

    /** Flips the open application's bookmark at once, and flips it back if the server refuses. */
    public fun toggleSaveSelectedApplication() {
        summary.toggleSaved()
    }

    private companion object {
        const val DEBOUNCE_MILLIS = 250L
        const val FRAMING_GRACE_MILLIS = 1_000L
    }
}

private suspend fun resolveInitialZone(
    mapPreferencesStore: MapPreferencesStore,
    zones: List<WatchZone>,
): WatchZone? {
    val savedId = mapPreferencesStore.readLastSelectedZoneId()
    return zones.firstOrNull { it.id == savedId } ?: zones.firstOrNull()
}
