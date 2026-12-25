package uk.towncrierapp.presentation.notifications

import android.content.Context
import android.content.Intent
import android.provider.Settings

/** Opens Android's notification settings for this app. */
internal fun openNotificationSettings(context: Context) {
    context.startActivity(
        Intent(Settings.ACTION_APP_NOTIFICATION_SETTINGS).putExtra(Settings.EXTRA_APP_PACKAGE, context.packageName),
    )
}
