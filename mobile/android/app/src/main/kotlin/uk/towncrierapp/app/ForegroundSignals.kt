package uk.towncrierapp.app

import android.app.Activity
import android.app.Application
import android.os.Bundle
import kotlinx.coroutines.MainScope
import kotlinx.coroutines.launch
import uk.towncrierapp.presentation.reviewprompt.ForegroundState
import uk.towncrierapp.presentation.reviewprompt.ReviewPromptTracker

/** Reports each time the app comes to the front to the review prompt and to [onForeground]. */
internal class ForegroundSignals(
    private val tracker: ReviewPromptTracker,
    private val onForeground: suspend () -> Unit,
) : Application.ActivityLifecycleCallbacks {
    private val state = ForegroundState()

    // The review dialog has to be launched from the main thread.
    private val scope = MainScope()

    override fun onActivityResumed(activity: Activity) {
        if (activity !is MainActivity) return
        val isReactivation = state.resumed() ?: return
        scope.launch { tracker.recordAppForegrounded(isReactivation) }
        scope.launch { onForeground() }
    }

    override fun onActivityStopped(activity: Activity) {
        if (activity is MainActivity) state.stopped(activity.isChangingConfigurations)
    }

    override fun onActivityCreated(
        activity: Activity,
        savedInstanceState: Bundle?,
    ): Unit = Unit

    override fun onActivityStarted(activity: Activity): Unit = Unit

    override fun onActivityPaused(activity: Activity): Unit = Unit

    override fun onActivitySaveInstanceState(
        activity: Activity,
        outState: Bundle,
    ): Unit = Unit

    override fun onActivityDestroyed(activity: Activity): Unit = Unit
}
