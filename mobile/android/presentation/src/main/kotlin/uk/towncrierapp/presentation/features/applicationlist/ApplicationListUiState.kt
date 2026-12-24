package uk.towncrierapp.presentation.features.applicationlist

import uk.towncrierapp.domain.applications.ApplicationFilter
import uk.towncrierapp.domain.applications.ApplicationSortOrder
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.presentation.features.ScreenPhase
import uk.towncrierapp.presentation.features.screenPhase

/**
 * [unreadCount] is derived from the loaded [applications], never the server `totalUnreadCount` (which drives
 * the OS badge only). [availableSorts] hides [ApplicationSortOrder.DISTANCE] whenever no zone is active.
 */
public data class ApplicationListUiState(
    val zones: List<WatchZone> = emptyList(),
    val selectedZoneId: WatchZoneId? = null,
    val applications: List<PlanningApplication> = emptyList(),
    val filter: ApplicationFilter = ApplicationFilter.All,
    val sort: ApplicationSortOrder = ApplicationSortOrder.DEFAULT,
    val nextCursor: String? = null,
    val isLoading: Boolean = true,
    val isRefreshing: Boolean = false,
    val isLoadingMore: Boolean = false,
    val loadHasBeenSlow: Boolean = false,
    val error: DomainError? = null,
    val nextPageError: DomainError? = null,
    // True while what is on screen is a successful read, which reading again must not replace with a skeleton.
    val hasLoaded: Boolean = false,
) {
    public val phase: ScreenPhase get() = screenPhase(applications.isNotEmpty(), isLoading && !hasLoaded, error)

    /** Why the list is empty, when [phase] is [ScreenPhase.Empty]. */
    public val emptyState: ApplicationListEmptyState
        get() =
            when {
                zones.isEmpty() -> ApplicationListEmptyState.NoZones
                filter == ApplicationFilter.All -> ApplicationListEmptyState.NoApplications
                else -> ApplicationListEmptyState.NoMatches
            }

    public val showsLargeZoneLoadingMessage: Boolean
        get() = loadHasBeenSlow && zones.any { it.id == selectedZoneId && it.isLarge }

    public val unreadCount: Int get() = applications.count { it.latestUnreadEvent != null }

    public val availableSorts: List<ApplicationSortOrder>
        get() = ApplicationSortOrder.entries.filter { it != ApplicationSortOrder.DISTANCE || selectedZoneId != null }
}

public enum class ApplicationListEmptyState {
    NoZones,
    NoApplications,
    NoMatches,
}
