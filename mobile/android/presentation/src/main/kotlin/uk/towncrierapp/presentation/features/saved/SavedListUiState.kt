package uk.towncrierapp.presentation.features.saved

import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.SavedApplication
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.presentation.features.ScreenPhase
import uk.towncrierapp.presentation.features.screenPhase

/**
 * `SavedListScreen` state. [displayed] drops legacy rows with a `null`
 * payload, narrows by [filter] (client-side only) when set, and is always
 * `savedAt` DESC.
 */
public data class SavedListUiState(
    val savedApplications: List<SavedApplication> = emptyList(),
    val filter: ApplicationStatus? = null,
    val isLoading: Boolean = true,
    val isRefreshing: Boolean = false,
    val error: DomainError? = null,
    val hasLoaded: Boolean = false,
) {
    public val phase: ScreenPhase get() =
        screenPhase(
            savedApplications.any { it.application != null },
            isLoading && !hasLoaded,
            error,
        )

    /** The status chips mean nothing until something is saved. */
    public val showsFilterChips: Boolean get() = savedApplications.any { it.application != null }

    /** What to say when [displayed] is empty. */
    public val emptyState: SavedListEmptyState
        get() =
            if (filter == null || !showsFilterChips) {
                SavedListEmptyState.NothingSaved
            } else {
                SavedListEmptyState.NoMatches
            }

    public val displayed: List<SavedApplication>
        get() =
            savedApplications
                .filter { it.application != null }
                .filter { filter == null || it.application?.status == filter }
                .sortedByDescending { it.savedAt }
}

public enum class SavedListEmptyState {
    NothingSaved,
    NoMatches,
}
