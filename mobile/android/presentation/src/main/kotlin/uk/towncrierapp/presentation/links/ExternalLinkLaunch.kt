package uk.towncrierapp.presentation.links

import android.content.ActivityNotFoundException
import android.content.Context
import android.content.Intent
import android.net.Uri
import androidx.browser.customtabs.CustomTabsIntent
import androidx.compose.material3.SnackbarHostState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import kotlinx.coroutines.launch
import uk.towncrierapp.presentation.R

/**
 * Opens a web or Play Store address outside the app, in a custom tab if [inTab]. Returns `false`, never throws, if
 * the address is of another kind or nothing on the device can show it.
 */
public fun Context.openExternalLink(
    url: String,
    inTab: Boolean = false,
): Boolean =
    openIfAllowed(url) { allowed ->
        val uri = Uri.parse(allowed).normalizeScheme()
        try {
            if (inTab) {
                CustomTabsIntent.Builder().build().launchUrl(this, uri)
            } else {
                startActivity(Intent(Intent.ACTION_VIEW, uri))
            }
            true
        } catch (ignored: ActivityNotFoundException) {
            false
        } catch (ignored: SecurityException) {
            false
        }
    }

/** Tells the user on [host] when an attempt to open a link did not work: pass the attempt's answer. */
@Composable
public fun rememberLinkReporter(host: SnackbarHostState): (Boolean) -> Boolean {
    val scope = rememberCoroutineScope()
    val message = stringResource(R.string.link_open_failed)
    return { opened ->
        if (!opened) {
            scope.launch {
                host.currentSnackbarData?.dismiss()
                host.showSnackbar(message)
            }
        }
        opened
    }
}

/** Opens a web page in a custom tab, saying so on [host] if nothing can show it. */
@Composable
public fun rememberWebPageOpener(host: SnackbarHostState): (String) -> Boolean {
    val context = LocalContext.current
    val report = rememberLinkReporter(host)
    return { url -> report(context.openExternalLink(url, inTab = true)) }
}
