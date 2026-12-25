package uk.towncrierapp.data.notifications

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import androidx.datastore.preferences.core.booleanPreferencesKey
import androidx.datastore.preferences.core.edit
import kotlinx.coroutines.flow.first
import uk.towncrierapp.domain.notifications.NotificationPermission
import uk.towncrierapp.domain.notifications.NotificationPermissionStatus
import java.io.IOException

private val REQUESTED_KEY = booleanPreferencesKey("notifications.permissionRequested")

/** [canPrompt] is false below API 33, where there is no dialog and only system settings can turn them on. */
public class DataStoreNotificationPermission(
    private val dataStore: DataStore<Preferences>,
    private val isEnabled: () -> Boolean,
    private val canPrompt: Boolean,
    private val isChannelBlocked: () -> Boolean = { false },
) : NotificationPermission {
    override suspend fun status(): NotificationPermissionStatus =
        when {
            // Only settings can turn a channel back on, so no prompt is offered.
            isChannelBlocked() -> NotificationPermissionStatus.DENIED

            isEnabled() -> NotificationPermissionStatus.GRANTED

            canPrompt && !wasRequested() -> NotificationPermissionStatus.NOT_DETERMINED

            else -> NotificationPermissionStatus.DENIED
        }

    @Suppress("SwallowedException")
    // Unrecorded, the screen offers to ask once more, which does no harm.
    override suspend fun recordRequest() {
        try {
            dataStore.edit { it[REQUESTED_KEY] = true }
        } catch (e: IOException) {
            // See above.
        }
    }

    @Suppress("SwallowedException")
    private suspend fun wasRequested(): Boolean =
        try {
            dataStore.data.first()[REQUESTED_KEY] == true
        } catch (e: IOException) {
            false
        }
}
