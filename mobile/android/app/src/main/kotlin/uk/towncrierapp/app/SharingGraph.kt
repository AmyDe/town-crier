package uk.towncrierapp.app

import kotlinx.coroutines.CoroutineScope
import uk.towncrierapp.data.sharing.ApiShareEventReporter
import uk.towncrierapp.domain.applications.ShareEventReporter

internal class SharingGraph(
    core: AppCore,
) {
    val reporter: ShareEventReporter = ApiShareEventReporter(core.anonymousApiClient)

    /** Outlives any screen, which the share sheet may have replaced by the time a target is picked. */
    val scope: CoroutineScope = core.options.scope
}
