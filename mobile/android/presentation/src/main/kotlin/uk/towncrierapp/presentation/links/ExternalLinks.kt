package uk.towncrierapp.presentation.links

private val OPENABLE_PREFIXES = listOf("https://", "http://", "market://")

/**
 * Hands [url] to [launch] only if it is a web or Play Store address. Returns whether something opened it, which
 * [launch] must answer.
 */
public fun openIfAllowed(
    url: String,
    launch: (String) -> Boolean,
): Boolean = OPENABLE_PREFIXES.any { url.startsWith(it, ignoreCase = true) } && launch(url)
