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

    /** The visible area of the most recent fetch that got as far as asking. */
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
        job =
            scope.launch {
                if (debounceMillis > 0) delay(debounceMillis)
                this@ClusterFetcher.viewport = viewport
                this@ClusterFetcher.zoom = zoom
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
     * same ground, and reframed where it does not.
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
        val isSameArea = previous?.hasSameAreaAs(selected) == true
        val lastViewport = viewport.takeIf { isSameArea }
        val lastZoom = zoom.takeIf { isSameArea }
        val frame =
            if (lastViewport != null && lastZoom != null) {
                lastViewport to lastZoom
            } else {
                MapViewport.initial(selected.centre, selected.radiusMetres)
            }
        state.update {
            val refreshed = it.copy(zones = zones, selectedZone = selected)
            if (previous == null || isSameArea) {
                refreshed
            } else {
                refreshed.copy(
                    selectedStatusFilter = it.selectedStatusFilter.takeIf { _ -> previous.id == selected.id },
                    clusters = emptyList(),
                    isLoading = true,
                    pendingCameraTarget = frame.first,
                )
            }
        }
        fetch(frame.first, frame.second)
    }

    // A failed refetch keeps the last good pins; an error is shown only when there is nothing else to show.
    private suspend fun show(
        viewport: MapViewport,
        zoom: Int,
    ) {
        val zoneId = state.value.selectedZone?.id ?: return
        try {
            val clusters = repository.fetchClusters(zoneId, viewport, zoom, state.value.selectedStatusFilter)
            state.update { it.copy(clusters = clusters, error = null, isLoading = false, hasLoaded = true) }
        } catch (e: CancellationException) {
            throw e
        } catch (e: DomainError) {
            state.update {
                it.copy(error = e.takeIf { _ -> it.clusters.isEmpty() }, isLoading = false, hasLoaded = true)
            }
        }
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
