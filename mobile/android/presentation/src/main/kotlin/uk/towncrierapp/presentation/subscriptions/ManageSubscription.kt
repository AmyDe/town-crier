package uk.towncrierapp.presentation.subscriptions

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import androidx.core.net.toUri

private const val SUBSCRIPTIONS_URL = "https://play.google.com/store/account/subscriptions"

/** Google Play's page for one subscription, or the list of them when [productId] is unknown. */
internal fun manageSubscriptionUrl(
    productId: String?,
    packageName: String,
): String = if (productId == null) SUBSCRIPTIONS_URL else "$SUBSCRIPTIONS_URL?sku=$productId&package=$packageName"

internal fun openSubscriptionManagement(
    context: Context,
    productId: String?,
) {
    val url = manageSubscriptionUrl(productId, context.packageName)
    try {
        context.startActivity(Intent(Intent.ACTION_VIEW, url.toUri()))
    } catch (
        @Suppress("SwallowedException") e: ActivityNotFoundException,
    ) {
        // A device with neither Play nor a browser has nowhere to send the user.
    }
}
