package uk.towncrierapp.app

import android.content.Context
import androidx.core.app.NotificationManagerCompat
import com.google.android.gms.tasks.Task
import com.google.firebase.FirebaseApp
import com.google.firebase.FirebaseOptions
import com.google.firebase.messaging.FirebaseMessaging
import kotlinx.coroutines.suspendCancellableCoroutine
import uk.towncrierapp.domain.devicetoken.PushTokenSource
import kotlin.coroutines.resume

/**
 * Starts Firebase where the build has a config, which the Google services plugin turns into resources. Without
 * one there is no token, and nothing of Firebase runs.
 */
internal fun pushPlatform(context: Context): PushPlatform {
    val options = FirebaseOptions.fromResource(context)
    if (options != null) {
        FirebaseApp.initializeApp(context, options)
        createAlertChannel(context)
    }
    return PushPlatform(
        tokens = if (options != null) FirebasePushTokenSource() else NoPushTokenSource,
        isAvailable = options != null,
        clearNotifications = { NotificationManagerCompat.from(context).cancelAll() },
    )
}

// The server sends to registration tokens, which Firebase deprecates in favour of installation ids.
@Suppress("DEPRECATION")
private class FirebasePushTokenSource : PushTokenSource {
    override suspend fun currentToken(): String? = FirebaseMessaging.getInstance().token.resultOrNull()

    override suspend fun deleteToken() {
        FirebaseMessaging.getInstance().deleteToken().resultOrNull()
    }
}

// A failure means no network or no Play services, which is an ordinary answer here.
private suspend fun <T> Task<T>.resultOrNull(): T? =
    suspendCancellableCoroutine { continuation ->
        addOnCompleteListener { task -> continuation.resume(if (task.isSuccessful) task.result else null) }
    }
