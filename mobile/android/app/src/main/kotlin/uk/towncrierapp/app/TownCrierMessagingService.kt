package uk.towncrierapp.app

import com.google.firebase.messaging.FirebaseMessagingService
import com.google.firebase.messaging.RemoteMessage
import kotlinx.coroutines.launch

/** Android makes this by name, from the manifest. */
public class TownCrierMessagingService : FirebaseMessagingService() {
    // As in FirebasePush.kt: the server still needs registration tokens.
    @Suppress("OVERRIDE_DEPRECATION", "DEPRECATION")
    override fun onNewToken(token: String) {
        val app = application as TownCrierApplication
        app.mainScope.launch {
            app.appGraph.push.registration
                .register()
        }
    }

    override fun onMessageReceived(message: RemoteMessage) {
        val shown = message.notification ?: return
        alertNotification(shown.title, shown.body, shown.tag, message.messageId, message.data)
            ?.let { showAlert(this, it) }
    }
}
