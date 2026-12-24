package uk.towncrierapp.presentation.features.notificationprefs

import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.notifications.NotificationPermissionStatus
import uk.towncrierapp.domain.profile.UserPreferences
import uk.towncrierapp.presentation.features.ScreenPhase
import uk.towncrierapp.presentation.features.screenPhase

/**
 * [preferences] is non-null only once the saved values have been read, so there are no defaults to show or to send
 * back over them. `pushEnabled` has no toggle and is round-tripped unchanged.
 */
public data class NotificationPreferencesUiState(
    val preferences: UserPreferences? = null,
    val isLoading: Boolean = true,
    val loadError: DomainError? = null,
    val saveError: DomainError? = null,
    val permission: NotificationPermissionStatus? = null,
    val zoneCount: Int? = null,
    val isCountingZones: Boolean = true,
) {
    public val phase: ScreenPhase get() = screenPhase(preferences != null, isLoading, loadError)
}
