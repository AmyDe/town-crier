package uk.towncrierapp.presentation.sharing

import uk.towncrierapp.domain.notifications.alertTarget

/**
 * The link an Activity intent should open, or `null`. A recreated Activity, or one relaunched from Recents,
 * still carries the intent that first started it, so its link has already been opened.
 */
public fun linkToOpen(
    data: String?,
    isRecreation: Boolean,
    isFromRecents: Boolean,
): DeepLink? = if (isRecreation || isFromRecents) null else data?.let(AppLinkParser::parse)

/** As [linkToOpen], for the extras of an intent from a tapped push. Any app can send them. */
public fun tapToOpen(
    extras: Map<String, String>,
    isRecreation: Boolean,
    isFromRecents: Boolean,
): DeepLink? = if (isRecreation || isFromRecents) null else alertTarget(extras)?.let(DeepLink::Alert)
