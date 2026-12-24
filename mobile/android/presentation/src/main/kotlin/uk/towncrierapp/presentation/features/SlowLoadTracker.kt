package uk.towncrierapp.presentation.features

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

internal const val SLOW_LOAD_DELAY_MILLIS = 3_000L

/**
 * Reports when the latest load runs longer than [delayMillis]. Only the token
 * of the latest [begin] can [end] a load, so a superseded load that finishes
 * late changes nothing. A load whose fetch is cancelled stays open until a
 * replacement run through [endingCurrent] completes, or [abandon] drops it.
 */
internal class SlowLoadTracker(
    private val scope: CoroutineScope,
    private val delayMillis: Long,
    private val onSlowChanged: (Boolean) -> Unit,
) {
    private var currentToken = 0
    private var timer: Job? = null

    fun begin(): Int {
        timer?.cancel()
        onSlowChanged(false)
        timer =
            scope.launch {
                delay(delayMillis)
                onSlowChanged(true)
            }
        return ++currentToken
    }

    /** For a cancelled load that nothing replaces. */
    fun abandon() {
        end(currentToken)
    }

    suspend fun endingCurrent(fetch: suspend () -> Unit) {
        val token = currentToken
        fetch()
        end(token)
    }

    fun end(token: Int) {
        if (token != currentToken) return
        timer?.cancel()
        onSlowChanged(false)
    }
}
