package uk.towncrierapp.app

import android.os.Build
import androidx.core.app.NotificationManagerCompat
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import uk.towncrierapp.data.notifications.DataStoreNotificationPermission
import uk.towncrierapp.data.settings.DataStoreAppearanceStore
import uk.towncrierapp.domain.notifications.NotificationPermission
import uk.towncrierapp.presentation.appearance.AppearanceCoordinator
import uk.towncrierapp.presentation.features.settings.exportDirectory
import java.io.File

internal class SettingsGraph(
    core: AppCore,
) {
    val cacheDir: File = core.platform.cacheDir

    val appearanceCoordinator = AppearanceCoordinator(core.storage.deviceStore(::DataStoreAppearanceStore))

    val notificationPermission: NotificationPermission =
        core.storage.deviceStore { preferences ->
            DataStoreNotificationPermission(
                preferences,
                isEnabled = { NotificationManagerCompat.from(core.platform.context.value).areNotificationsEnabled() },
                canPrompt = Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU,
                isChannelBlocked = { isAlertChannelBlocked(core.platform.context.value) },
            )
        }

    init {
        core.storage.accountData.register {
            withContext(Dispatchers.IO) {
                check(exportDirectory(cacheDir).deleteRecursively()) { "Export not deleted" }
            }
        }
    }
}
