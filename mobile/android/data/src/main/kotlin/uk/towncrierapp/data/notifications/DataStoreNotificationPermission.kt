package uk.towncrierapp.data.notifications

import androidx.datastore.core.DataStore
import androidx.datastore.preferences.core.Preferences
import uk.towncrierapp.domain.notifications.NotificationPermission
import uk.towncrierapp.domain.notifications.NotificationPermissionStatus

public class DataStoreNotificationPermission(
    private val dataStore: DataStore<Preferences>,
    private val isEnabled: () -> Boolean,
    private val canPrompt: Boolean,
) : NotificationPermission {
    override suspend fun status(): NotificationPermissionStatus = NotificationPermissionStatus.GRANTED

    override suspend fun recordRequest(): Unit = Unit
}
