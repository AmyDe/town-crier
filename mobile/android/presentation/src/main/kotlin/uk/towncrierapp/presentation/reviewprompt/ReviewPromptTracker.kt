package uk.towncrierapp.presentation.reviewprompt

import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import uk.towncrierapp.domain.reviewprompt.ReviewPromptDecision
import uk.towncrierapp.domain.reviewprompt.ReviewPromptPolicy
import uk.towncrierapp.domain.reviewprompt.ReviewPromptState
import uk.towncrierapp.domain.reviewprompt.ReviewPromptStore
import uk.towncrierapp.domain.reviewprompt.ReviewRequester
import uk.towncrierapp.domain.reviewprompt.ReviewSignal
import java.time.Clock

/**
 * The store review prompt. Persists what [ReviewPromptPolicy] decides on each signal and, when it says so, asks
 * [ReviewRequester] to show the dialog.
 */
public class ReviewPromptTracker(
    private val store: ReviewPromptStore,
    private val requester: ReviewRequester,
    private val clock: Clock = Clock.systemUTC(),
    private val policy: ReviewPromptPolicy = ReviewPromptPolicy(clock),
) {
    // Signals arrive from unrelated coroutines, and each one reads then writes the whole state.
    private val recording = Mutex()

    /** True while no prompt may be shown for the rest of this session. */
    public var isSessionSuppressed: Boolean = false
        private set

    /**
     * Suppresses any review prompt for the rest of this session. Call during
     * onboarding, when a post-purchase prompt fires, and on friction.
     */
    public fun suppressThisSession() {
        isSessionSuppressed = true
    }

    /** Lifts [suppressThisSession] when the account changes. */
    public fun resetSession() {
        isSessionSuppressed = false
    }

    /**
     * Records an engagement signal: updates the persisted state via the
     * policy and, on a FIRE decision, requests the native review dialog.
     */
    public suspend fun recordSignal(
        signal: ReviewSignal,
        isReactivation: Boolean = false,
    ) {
        val outcome =
            recording.withLock {
                val state = establishFirstLaunchDateIfNeeded(store.load())
                policy.evaluate(signal, state, isSessionSuppressed, isReactivation).also { store.save(it.state) }
            }
        if (outcome.decision == ReviewPromptDecision.FIRE) {
            requester.requestReview()
        }
    }

    /**
     * Records a loyalty active-day signal on app foreground. [isReactivation]
     * is `true` only for a background-to-active re-entry, never the
     * cold-launch render.
     */
    public suspend fun recordAppForegrounded(isReactivation: Boolean) {
        recordSignal(ReviewSignal.ActiveDay, isReactivation)
    }

    /** Anchors the account-age guard the first time the tracker runs on a device. */
    private suspend fun establishFirstLaunchDateIfNeeded(state: ReviewPromptState): ReviewPromptState {
        if (state.firstLaunchDate != null) return state
        val updated = state.copy(firstLaunchDate = clock.instant())
        store.save(updated)
        return updated
    }
}
