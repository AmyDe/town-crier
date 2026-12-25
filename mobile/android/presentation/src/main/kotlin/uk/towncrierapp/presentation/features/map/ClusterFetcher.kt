package uk.towncrierapp.presentation.features.map

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.update
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.PlanningApplicationRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.map.area
import uk.towncrierapp.domain.map.framingKey
import uk.towncrierapp.domain.map.zoom
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.presentation.features.SlowLoadTracker
import uk.towncrierapp.presentation.maps.LatestRequest
import uk.towncrierapp.presentation.maps.isSameAs

/**
 * Keeps one cluster fetch alive at a time, so the last request always wins the map, never whichever happens to be
 * the last to complete.
 */
internal class ClusterFetcher(
    private val scope: CoroutineScope,
    private val repository: PlanningApplicationRepository,
    private val state: MutableStateFlow<MapUiState>,
    private val slowLoad: SlowLoadTracker,
    private val framingGraceMillis: Long,
) {
    private val requests =
        LatestRequest<ClusterRequest>(scope) { mine, theirs -> mine.matches(theirs) }

    /** The most recently requested area, set before any debounce so that a filter change fetches it. */
    var viewport: MapViewport? = null
        private set
    var zoom: Int? = null
        private set

    val isFetching: Boolean get() = requests.isFetching

    fun fetch(
        viewport: MapViewport,
        zoom: Int,
        debounceMillis: Long = 0,
    ) {
        this.viewport = viewport
        this.zoom = zoom
        requests.send(request(viewport, zoom), debounceMillis) {
            var succeeded = true
            slowLoad.endingCurrent { succeeded = show(viewport, zoom) }
            succeeded
        }
    }

    /** Fetches what the camera now shows, unless that is what was last asked for. */
    fun fetchVisible(
        viewport: MapViewport,
        zoom: Int,
        debounceMillis: Long,
    ) {
        if (!requests.isLatest(request(viewport, zoom))) fetch(viewport, zoom, debounceMillis)
    }

    fun forget() {
        requests.forget()
        viewport = null
        zoom = null
    }

    private fun request(
        viewport: MapViewport,
        zoom: Int,
    ) = ClusterRequest(state.value.selectedZone?.id, viewport, zoom, state.value.selectedStatusFilter)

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
            // With a zone the map can go up, so that the camera can say what it shows.
            val refreshed = it.copy(zones = zones, selectedZone = selected, zonesError = null, hasLoaded = true)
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
            fetchFraming(selected, framingGraceMillis)
        }
    }

    /** Stands in for the camera's report of [zone]'s area, which replaces it, in case none comes. */
    fun fetchFraming(
        zone: WatchZone,
        debounceMillis: Long,
    ) {
        val framing = zone.area.framing
        fetch(framing, framing.zoom, debounceMillis)
    }

    // A failed refetch keeps the last good pins, with the error beside them.
    private suspend fun show(
        viewport: MapViewport,
        zoom: Int,
    ): Boolean {
        val zoneId = state.value.selectedZone?.id ?: return true
        return try {
            val clusters = repository.fetchClusters(zoneId, viewport, zoom, state.value.selectedStatusFilter)
            state.update {
                it.copy(clusters = clusters, pinsError = null, tapFailure = null, isLoading = false, hasLoaded = true)
            }
            true
        } catch (e: CancellationException) {
            throw e
        } catch (e: DomainError) {
            state.update { it.copy(pinsError = e, isLoading = false, hasLoaded = true) }
            false
        }
    }
}

private data class ClusterRequest(
    val zoneId: WatchZoneId?,
    val viewport: MapViewport,
    val zoom: Int,
    val status: ApplicationStatus?,
) {
    fun matches(other: ClusterRequest): Boolean =
        zoneId == other.zoneId && zoom == other.zoom && status == other.status && viewport.isSameAs(other.viewport)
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
