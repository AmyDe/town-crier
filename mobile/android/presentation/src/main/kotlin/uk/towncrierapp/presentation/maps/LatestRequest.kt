package uk.towncrierapp.presentation.maps

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.map.MapViewport
import kotlin.math.abs

/**
 * Keeps one map read alive at a time, so the last request always wins, never whichever happens to be the last to
 * complete. It remembers what was asked for, so that a camera repeating it sends nothing.
 */
internal class LatestRequest<K : Any>(
    private val scope: CoroutineScope,
    private val isSame: (K, K) -> Boolean,
) {
    private var job: Job? = null

    // What is on its way or on screen; `null` once it fails, so that asking again reads it.
    private var latest: K? = null

    val isFetching: Boolean get() = job?.isActive == true

    /** Replaces whatever is under way. [read] answers whether it succeeded. */
    fun send(
        request: K,
        debounceMillis: Long = 0,
        read: suspend () -> Boolean,
    ) {
        job?.cancel()
        latest = request
        job =
            scope.launch {
                if (debounceMillis > 0) delay(debounceMillis)
                if (!read()) latest = null
            }
    }

    fun isLatest(request: K): Boolean = latest?.let { isSame(it, request) } == true

    fun forget() {
        job?.cancel()
        latest = null
    }
}

private const val SAME_EDGE_DEGREES = 0.00001

/** The camera does not give back an area to the last decimal place. */
internal fun MapViewport.isSameAs(other: MapViewport): Boolean =
    listOf(west - other.west, south - other.south, east - other.east, north - other.north)
        .all { abs(it) < SAME_EDGE_DEGREES }
