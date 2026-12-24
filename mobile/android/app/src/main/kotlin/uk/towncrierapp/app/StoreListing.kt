package uk.towncrierapp.app

import uk.towncrierapp.presentation.features.forceupdate.PLAY_STORE_URL

private const val PLAY_APP_URL = "market://details?id=uk.towncrierapp.mobile"

/** Opens the Play listing for "Rate the App". [open] returns whether something could show the address. */
internal fun openStoreListing(open: (String) -> Boolean) {
    if (!open(PLAY_APP_URL)) open(PLAY_STORE_URL)
}
