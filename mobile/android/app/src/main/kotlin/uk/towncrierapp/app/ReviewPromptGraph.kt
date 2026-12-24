package uk.towncrierapp.app

import uk.towncrierapp.data.reviewprompt.DataStoreReviewPromptStore
import uk.towncrierapp.presentation.reviewprompt.ReviewPromptTracker

internal class ReviewPromptGraph(
    core: AppCore,
) {
    val tracker =
        ReviewPromptTracker(
            store = core.storage.deviceStore(::DataStoreReviewPromptStore),
            requester = PlayReviewRequester(core.platform.activityProvider),
            clock = core.options.clock,
        )

    init {
        core.storage.accountData.register { tracker.resetSession() }
    }
}
