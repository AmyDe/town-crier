package uk.towncrierapp.app

import uk.towncrierapp.presentation.features.forceupdate.PLAY_STORE_URL

private const val PLAY_APP_URL = "market://details?id=uk.towncrierapp.mobile"

/**
 * Opens the Play listing, in the Play app if it can. [open] returns whether something could show the address,
 * and so does this.
 */
internal fun openStoreListing(open: (String) -> Boolean): Boolean {
    if (!open(PLAY_APP_URL)) open(PLAY_STORE_URL)
    return true
}
