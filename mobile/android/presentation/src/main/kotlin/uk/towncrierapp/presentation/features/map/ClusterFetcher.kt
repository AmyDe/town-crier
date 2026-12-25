package uk.towncrierapp.presentation.features.map

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.applications.PlanningApplicationRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.map.area
import uk.towncrierapp.domain.map.framingKey
import uk.towncrierapp.domain.map.zoom
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.presentation.features.SlowLoadTracker

/**
 * Keeps one cluster fetch alive at a time, so the last request always wins the map, never whichever happens to be
 * the last to complete.
 */
internal class ClusterFetcher(
    private val scope: CoroutineScope,
    private val repository: PlanningApplicationRepository,
    private val state: MutableStateFlow<MapUiState>,
    private val slowLoad: SlowLoadTracker,
) {
    private var job: Job? = null

    /** The most recently requested area, set before any debounce so that a filter change fetches it. */
    var viewport: MapViewport? = null
        private set
    var zoom: Int? = null
        private set

    val isFetching: Boolean get() = job?.isActive == true

    fun fetch(
        viewport: MapViewport,
        zoom: Int,
        debounceMillis: Long = 0,
    ) {
        job?.cancel()
        this.viewport = viewport
        this.zoom = zoom
        job =
            scope.launch {
                if (debounceMillis > 0) delay(debounceMillis)
                slowLoad.endingCurrent { show(viewport, zoom) }
            }
    }

    fun forget() {
        job?.cancel()
        viewport = null
        zoom = null
    }

    /**
     * Shows a fresh read of the zones: the area being looked at is fetched again where [selected] still covers the
     * same ground, and the whole of its area where it does not.
     */
    fun showZones(
        zones: List<WatchZone>,
        selected: WatchZone?,
        loadToken: Int,
    ) {
        val previous = state.value.selectedZone
        if (selected == null) {
            forget()
            slowLoad.end(loadToken)
            state.update { it.withoutZone(zones) }
            return
        }
        val isSameArea = previous?.framingKey == selected.framingKey
        val lastViewport = viewport.takeIf { isSameArea }
        val lastZoom = zoom.takeIf { isSameArea }
        state.update {
            val refreshed = it.copy(zones = zones, selectedZone = selected, zonesError = null)
            if (previous == null || isSameArea) {
                refreshed
            } else {
                refreshed.copy(
                    selectedStatusFilter = it.selectedStatusFilter.takeIf { _ -> previous.id == selected.id },
                    clusters = emptyList(),
                    isLoading = true,
                )
            }
        }
        if (lastViewport != null && lastZoom != null) {
            fetch(lastViewport, lastZoom)
        } else {
            val framing = selected.area.framing
            fetch(framing, framing.zoom)
        }
    }

    // A failed refetch keeps the last good pins, with the error beside them.
    private suspend fun show(
        viewport: MapViewport,
        zoom: Int,
    ) {
        val zoneId = state.value.selectedZone?.id ?: return
        try {
            val clusters = repository.fetchClusters(zoneId, viewport, zoom, state.value.selectedStatusFilter)
            state.update {
                it.copy(clusters = clusters, pinsError = null, tapFailure = null, isLoading = false, hasLoaded = true)
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: DomainError) {
            state.update { it.copy(pinsError = e, isLoading = false, hasLoaded = true) }
        }
    }
}

private fun MapUiState.withoutZone(zones: List<WatchZone>): MapUiState =
    copy(
        zones = zones,
        selectedZone = null,
        selectedStatusFilter = null,
        clusters = emptyList(),
        zonesError = null,
        pinsError = null,
        tapFailure = null,
        isLoading = false,
        hasLoaded = true,
    )
