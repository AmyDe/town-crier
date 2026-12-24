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
