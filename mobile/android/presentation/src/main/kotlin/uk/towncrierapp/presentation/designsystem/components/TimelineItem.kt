package uk.towncrierapp.presentation.designsystem.components

import uk.towncrierapp.domain.applications.StatusEvent

/** One entry of a status timeline; [isCurrent] marks the latest. */
public data class TimelineItem(
    public val event: StatusEvent,
    public val isCurrent: Boolean,
)
