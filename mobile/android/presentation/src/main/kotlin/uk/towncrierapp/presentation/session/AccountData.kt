package uk.towncrierapp.presentation.session

import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.currentCoroutineContext
import kotlinx.coroutines.ensureActive
import kotlinx.coroutines.withContext
import uk.towncrierapp.domain.auth.AccountErasureMarker

/**
 * Everything held about an account outside its ViewModels, on disk or in memory. Whatever holds such data
 * registers how to erase it, while the app is being wired and before any session starts. Device preferences such
 * as appearance do not belong here.
 */
public class AccountData(
    private val erasureMarker: AccountErasureMarker,
) {
    private val erasures = mutableListOf<suspend () -> Unit>()

    private val sessionEndErasures = mutableListOf<suspend () -> Unit>()

    /** Adds a step that only [eraseAtSessionEnd] runs, for data that a sign-in must be able to read. */
    public fun registerAtSessionEnd(erasure: suspend () -> Unit) {
        sessionEndErasures += erasure
    }

    /** Adds a step that [erase] and [eraseAtSessionEnd] run. */
    public fun register(erasure: suspend () -> Unit) {
        erasures += erasure
    }

    /**
     * Runs every registered step even if earlier ones fail, and does not throw. A failure leaves the erasure
     * pending for [eraseIfPending], including across process death.
     */
    public suspend fun erase() {
        run(erasures)
    }

    /** [erase], plus the steps added with [registerAtSessionEnd]. */
    public suspend fun eraseAtSessionEnd() {
        run(erasures + sessionEndErasures)
    }

    private suspend fun run(steps: List<suspend () -> Unit>) {
        withContext(NonCancellable) {
            attempt { erasureMarker.setErasurePending(true) }
            var erasedEverything = true
            for (erasure in steps) {
                erasedEverything = attempt(erasure) && erasedEverything
            }
            if (erasedEverything) attempt { erasureMarker.setErasurePending(false) }
        }
    }

    /** Finishes an erasure that did not complete. An unreadable marker counts as pending. */
    public suspend fun eraseIfPending() {
        var pending = true
        attempt { pending = erasureMarker.isErasurePending() }
        if (pending) eraseAtSessionEnd()
    }

    @Suppress("SwallowedException", "TooGenericExceptionCaught")
    // Nothing above can act on a failed step, and it must not stop the others or crash the app.
    private suspend fun attempt(step: suspend () -> Unit): Boolean =
        try {
            step()
            true
        } catch (e: Exception) {
            currentCoroutineContext().ensureActive()
            false
        }
}
