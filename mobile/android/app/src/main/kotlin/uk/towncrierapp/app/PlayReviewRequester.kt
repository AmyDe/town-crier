package uk.towncrierapp.app

import com.google.android.gms.tasks.Task
import com.google.android.play.core.review.ReviewInfo
import com.google.android.play.core.review.ReviewManagerFactory
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.suspendCancellableCoroutine
import uk.towncrierapp.data.auth.CurrentActivityProvider
import uk.towncrierapp.domain.reviewprompt.ReviewRequester
import kotlin.coroutines.resume
import kotlin.coroutines.resumeWithException

/**
 * The automatic review prompt through Play In-App Review. Play may show nothing and still report success, so no button
 * may use it; "Rate the App" opens the listing instead.
 */
internal class PlayReviewRequester(
    private val activityProvider: CurrentActivityProvider,
) : ReviewRequester {
    @Suppress("TooGenericExceptionCaught", "SwallowedException")
    // A background ask must never surface an error, whatever fails.
    override suspend fun requestReview() {
        try {
            requestReviewFlow(activityProvider)
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            // See above.
        }
    }
}

private suspend fun requestReviewFlow(activityProvider: CurrentActivityProvider) {
    val activity = activityProvider.currentActivity() ?: error("no foreground activity to present the review flow")
    val manager = ReviewManagerFactory.create(activity)
    val reviewInfo: ReviewInfo = manager.requestReviewFlow().await()
    manager.launchReviewFlow(activity, reviewInfo).await()
}

/** Minimal Task-to-suspend bridge — avoids depending on the exact review-ktx extension names. */
private suspend fun <T> Task<T>.await(): T =
    suspendCancellableCoroutine { continuation ->
        addOnSuccessListener { result -> continuation.resume(result) }
        addOnFailureListener { error -> continuation.resumeWithException(error) }
    }
