package uk.towncrierapp.app

import android.annotation.SuppressLint
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import androidx.core.app.NotificationChannelCompat
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import androidx.core.content.ContextCompat
import uk.towncrierapp.mobile.R

// The server names this channel in every push.
internal const val ALERTS_CHANNEL_ID = "alerts"

private val ALERT_KEYS = listOf("applicationRef", "authorityId")

/** A push to show while the app is in front. Android shows nothing then unless the app does. */
internal data class AlertNotification(
    val title: String,
    val body: String,
    /** A later push with the same tag replaces this one. */
    val tag: String?,
    val id: Int,
    val data: Map<String, String>,
)

/** `null` for a push with nothing to show. */
internal fun alertNotification(
    title: String?,
    body: String?,
    tag: String?,
    messageId: String?,
    data: Map<String, String>,
): AlertNotification? {
    if (title.isNullOrBlank() || body.isNullOrBlank()) return null
    // Android shows a tagged push of its own under id 0, so this one replaces it.
    val id = if (tag == null) messageId.hashCode() else 0
    return AlertNotification(title, body, tag, id, data)
}

/** The extras of [intent] that say which application a push is about. Any app can send them. */
@Suppress("TooGenericExceptionCaught", "SwallowedException")
// Extras that another app built can fail to unparcel, and then there is nothing to open.
internal fun alertExtras(intent: Intent): Map<String, String> =
    try {
        ALERT_KEYS.mapNotNull { key -> intent.getStringExtra(key)?.let { key to it } }.toMap()
    } catch (e: RuntimeException) {
        emptyMap()
    }

internal fun createAlertChannel(context: Context) {
    val channel =
        NotificationChannelCompat
            .Builder(ALERTS_CHANNEL_ID, NotificationManagerCompat.IMPORTANCE_HIGH)
            .setName(context.getString(R.string.notification_channel_alerts_name))
            .setDescription(context.getString(R.string.notification_channel_alerts_description))
            .setShowBadge(true)
            .build()
    NotificationManagerCompat.from(context).createNotificationChannel(channel)
}

internal fun isAlertChannelBlocked(context: Context): Boolean =
    NotificationManagerCompat.from(context).getNotificationChannelCompat(ALERTS_CHANNEL_ID)?.importance ==
        NotificationManagerCompat.IMPORTANCE_NONE

@SuppressLint("MissingPermission") // areNotificationsEnabled is false without the permission.
internal fun showAlert(
    context: Context,
    alert: AlertNotification,
) {
    val manager = NotificationManagerCompat.from(context)
    if (!manager.areNotificationsEnabled()) return
    val tap =
        Intent(context, MainActivity::class.java).addFlags(
            Intent.FLAG_ACTIVITY_CLEAR_TOP or Intent.FLAG_ACTIVITY_SINGLE_TOP,
        )
    alert.data.forEach { (key, value) -> tap.putExtra(key, value) }
    val notification =
        NotificationCompat
            .Builder(context, ALERTS_CHANNEL_ID)
            .setSmallIcon(R.drawable.ic_notification)
            .setColor(ContextCompat.getColor(context, R.color.notification_accent))
            .setContentTitle(alert.title)
            .setContentText(alert.body)
            .setStyle(NotificationCompat.BigTextStyle().bigText(alert.body))
            .setPriority(NotificationCompat.PRIORITY_HIGH)
            .setAutoCancel(true)
            .setContentIntent(
                // The request code keeps one notification's extras from replacing another's.
                PendingIntent.getActivity(
                    context,
                    (alert.tag ?: alert.id.toString()).hashCode(),
                    tap,
                    PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE,
                ),
            ).build()
    manager.notify(alert.tag, alert.id, notification)
}
