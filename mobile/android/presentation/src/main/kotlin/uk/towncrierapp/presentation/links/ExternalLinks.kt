package uk.towncrierapp.presentation.links

/** Hands [url] to [launch]; returns whether something opened it. */
public fun openIfAllowed(
    url: String,
    launch: (String) -> Boolean,
): Boolean = launch(url)
