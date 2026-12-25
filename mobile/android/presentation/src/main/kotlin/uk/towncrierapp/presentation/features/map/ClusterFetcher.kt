package uk.towncrierapp.presentation.features.map

import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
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
import kotlin.math.abs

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
    private var job: Job? = null

    // What is on its way or on screen; `null` once it fails, so that asking again fetches it.
    private var latest: ClusterRequest? = null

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
        latest = request(viewport, zoom)
        job =
            scope.launch {
                if (debounceMillis > 0) delay(debounceMillis)
                slowLoad.endingCurrent { show(viewport, zoom) }
            }
    }

    /** Fetches what the camera now shows, unless that is what was last asked for. */
    fun fetchVisible(
        viewport: MapViewport,
        zoom: Int,
        debounceMillis: Long,
    ) {
        if (latest?.matches(request(viewport, zoom)) != true) fetch(viewport, zoom, debounceMillis)
    }

    fun forget() {
        job?.cancel()
        latest = null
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
            latest = null
            state.update { it.copy(pinsError = e, isLoading = false, hasLoaded = true) }
        }
    }
}

private const val SAME_EDGE_DEGREES = 0.00001

private data class ClusterRequest(
    val zoneId: WatchZoneId?,
    val viewport: MapViewport,
    val zoom: Int,
    val status: ApplicationStatus?,
) {
    // The camera does not give back an area to the last decimal place.
    fun matches(other: ClusterRequest): Boolean =
        zoneId == other.zoneId &&
            zoom == other.zoom &&
            status == other.status &&
            viewport.edges.zip(other.viewport.edges).all { (mine, theirs) -> abs(mine - theirs) < SAME_EDGE_DEGREES }
}

private val MapViewport.edges: List<Double> get() = listOf(west, south, east, north)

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
