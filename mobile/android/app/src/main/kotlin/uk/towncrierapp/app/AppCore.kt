package uk.towncrierapp.app

import uk.towncrierapp.data.api.AnonymousApiClient
import uk.towncrierapp.data.api.ApiClient

/** What every feature graph is built from. */
internal class AppCore(
    val platform: AppPlatform,
    val storage: LocalStorage,
    val apiClient: ApiClient,
    val anonymousApiClient: AnonymousApiClient,
    val options: AppGraphOptions,
)
