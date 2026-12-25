package uk.towncrierapp.app

import uk.towncrierapp.data.api.AnonymousApiClient
import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.data.api.HttpTransport

/** What every feature graph is built from. */
internal class AppCore(
    val platform: AppPlatform,
    val storage: LocalStorage,
    val apiClient: ApiClient,
    val anonymousApiClient: AnonymousApiClient,
    val transport: HttpTransport,
    val options: AppGraphOptions,
)
