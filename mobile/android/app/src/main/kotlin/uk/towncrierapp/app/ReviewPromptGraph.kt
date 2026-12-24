package uk.towncrierapp.app

import uk.towncrierapp.data.reviewprompt.DataStoreReviewPromptStore
import uk.towncrierapp.presentation.reviewprompt.ReviewPromptTracker
import java.time.ZoneId

internal class ReviewPromptGraph(
    core: AppCore,
) {
    val tracker =
        ReviewPromptTracker(
            store = core.storage.deviceStore(::DataStoreReviewPromptStore),
            requester = PlayReviewRequester(core.platform.activityProvider),
            // Distinct active days are the user's days, not UTC's.
            clock = core.options.clock.withZone(ZoneId.systemDefault()),
        )

    init {
        core.storage.accountData.register { tracker.resetSession() }
    }
}
