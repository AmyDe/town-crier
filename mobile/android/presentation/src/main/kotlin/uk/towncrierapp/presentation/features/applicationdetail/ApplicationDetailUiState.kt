package uk.towncrierapp.presentation.features.applicationdetail

import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.StatusEvent
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.presentation.designsystem.components.TimelineItem

/**
 * [application] starts as the row passed in from the list or saved screen and is replaced once
 * [ApplicationDetailViewModel.refresh]'s by-id fetch completes. [canShare] is true only once that fetch has
 * supplied an `authoritySlug`, which list and saved rows never carry.
 */
public data class ApplicationDetailUiState(
    val application: PlanningApplication,
    val isRefreshing: Boolean = false,
    val isSaved: Boolean = false,
    val authoritySlug: String? = null,
    val error: DomainError? = null,
    val canSave: Boolean = true,
) {
    public val canShare: Boolean get() = authoritySlug != null

    /** Oldest first, the last entry current. With no history it is the current status on the received date. */
    public val timeline: List<TimelineItem>
        get() {
            val events =
                application.statusHistory
                    .sortedBy { it.date }
                    .ifEmpty { listOf(StatusEvent(application.status, application.receivedDate)) }
            return events.mapIndexed { index, event -> TimelineItem(event, isCurrent = index == events.lastIndex) }
        }
}
