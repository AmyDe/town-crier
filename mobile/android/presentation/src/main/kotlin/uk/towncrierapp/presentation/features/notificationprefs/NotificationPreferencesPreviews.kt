package uk.towncrierapp.presentation.features.notificationprefs

import android.content.res.Configuration
import androidx.compose.runtime.Composable
import androidx.compose.ui.tooling.preview.Preview
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.notifications.NotificationPermissionStatus
import uk.towncrierapp.domain.profile.DigestDay
import uk.towncrierapp.domain.profile.UserPreferences
import uk.towncrierapp.presentation.designsystem.TownCrierTheme

private val aPreviewPreferences =
    UserPreferences(
        pushEnabled = true,
        digestDay = DigestDay.MONDAY,
        emailDigestEnabled = true,
        savedDecisionPush = true,
        savedDecisionEmail = true,
    )

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun NotificationPreferencesScreenPreview() {
    NotificationPreferencesPreview(NotificationPermissionStatus.GRANTED)
}

@Preview(name = "not asked yet")
@Composable
private fun NotificationPreferencesScreenNotAskedPreview() {
    NotificationPreferencesPreview(NotificationPermissionStatus.NOT_DETERMINED)
}

@Preview(name = "save failed, 200% font", fontScale = 2f)
@Preview(name = "save failed, 200% font, landscape", fontScale = 2f, widthDp = 640, heightDp = 360)
@Composable
private fun NotificationPreferencesScreenSaveFailedPreview() {
    NotificationPreferencesPreview(NotificationPermissionStatus.GRANTED, DomainError.NetworkUnavailable)
}

@Composable
private fun NotificationPreferencesPreview(
    permission: NotificationPermissionStatus,
    saveError: DomainError? = null,
) {
    TownCrierTheme {
        NotificationPreferencesScreen(
            state =
                NotificationPreferencesUiState(
                    preferences = aPreviewPreferences,
                    isLoading = false,
                    saveError = saveError,
                ),
            setup = NotificationSetupUiState(permission = permission, zoneCount = 2, isCountingZones = false),
            onBack = {},
            onTurnOnClick = {},
            onSystemSettingsClick = {},
            onZonesClick = {},
            onSavedDecisionPushChange = {},
            onSavedDecisionEmailChange = {},
            onEmailDigestEnabledChange = {},
            onDigestDayChange = {},
            onRetry = {},
        )
    }
}
