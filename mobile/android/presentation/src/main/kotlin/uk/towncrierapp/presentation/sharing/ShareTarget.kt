package uk.towncrierapp.presentation.sharing

import uk.towncrierapp.domain.applications.ShareDestination

private val destinations =
    mapOf(
        "com.google.android.apps.messaging" to ShareDestination.MESSAGES,
        "com.samsung.android.messaging" to ShareDestination.MESSAGES,
        "com.android.mms" to ShareDestination.MESSAGES,
        "com.google.android.gm" to ShareDestination.MAIL,
        "com.microsoft.office.outlook" to ShareDestination.MAIL,
        "com.yahoo.mobile.client.android.mail" to ShareDestination.MAIL,
        "com.samsung.android.email.provider" to ShareDestination.MAIL,
        "ch.protonmail.android" to ShareDestination.MAIL,
        "com.whatsapp" to ShareDestination.WHATSAPP,
        "com.whatsapp.w4b" to ShareDestination.WHATSAPP,
        "com.facebook.katana" to ShareDestination.FACEBOOK,
        "com.facebook.lite" to ShareDestination.FACEBOOK,
    )

/** The destination total for the app picked in the share sheet; [ShareDestination.OTHER] if not recognised. */
public fun shareDestinationFor(packageName: String?): ShareDestination =
    destinations[packageName] ?: ShareDestination.OTHER
