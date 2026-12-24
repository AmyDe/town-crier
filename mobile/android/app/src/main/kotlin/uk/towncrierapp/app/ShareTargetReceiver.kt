package uk.towncrierapp.app

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import androidx.core.content.IntentCompat
import kotlinx.coroutines.launch
import uk.towncrierapp.presentation.sharing.shareDestinationFor

/** Opens the system share sheet for [url] and asks to be told which app is picked. */
internal fun openShareSheet(
    context: Context,
    url: String,
) {
    val send =
        Intent(Intent.ACTION_SEND)
            .setType("text/plain")
            .putExtra(Intent.EXTRA_TEXT, url)
    // Mutable because the system adds the chosen app to it.
    val picked =
        PendingIntent.getBroadcast(
            context,
            0,
            Intent(context, ShareTargetReceiver::class.java),
            PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_MUTABLE,
        )
    context.startActivity(Intent.createChooser(send, null, picked.intentSender))
}

/** Adds the app picked in the share sheet to the anonymous share totals. */
public class ShareTargetReceiver : BroadcastReceiver() {
    override fun onReceive(
        context: Context,
        intent: Intent,
    ) {
        val chosen =
            IntentCompat.getParcelableExtra(intent, Intent.EXTRA_CHOSEN_COMPONENT, ComponentName::class.java)
        val sharing = (context.applicationContext as TownCrierApplication).appGraph.sharing
        val pending = goAsync()
        sharing.scope.launch {
            try {
                sharing.reporter.report(shareDestinationFor(chosen?.packageName))
            } finally {
                pending.finish()
            }
        }
    }
}
