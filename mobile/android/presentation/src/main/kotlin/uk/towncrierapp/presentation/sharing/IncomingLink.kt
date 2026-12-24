package uk.towncrierapp.presentation.sharing

/**
 * The link an Activity intent should open, or `null`. A recreated Activity, or one relaunched from Recents,
 * still carries the intent that first started it, so its link has already been opened.
 */
public fun linkToOpen(
    data: String?,
    isRecreation: Boolean,
    isFromRecents: Boolean,
): DeepLink? = if (isRecreation || isFromRecents) null else data?.let(AppLinkParser::parse)
