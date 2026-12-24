package uk.towncrierapp.data.sharing

import kotlinx.coroutines.withTimeoutOrNull
import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import uk.towncrierapp.data.api.AnonymousApiClient
import uk.towncrierapp.data.api.ApiEndpoint
import uk.towncrierapp.domain.applications.ShareDestination
import uk.towncrierapp.domain.applications.ShareEventReporter
import uk.towncrierapp.domain.auth.DomainError

private const val REPORT_TIMEOUT_MILLIS = 5_000L

public class ApiShareEventReporter(
    private val apiClient: AnonymousApiClient,
) : ShareEventReporter {
    @Suppress("SwallowedException") // A lost total is not worth telling the user about.
    override suspend fun report(destination: ShareDestination) {
        val body = buildJsonObject { put("destination", destination.wireValue) }.toString()
        // Well inside the time Android gives the broadcast receiver that reports a share.
        withTimeoutOrNull(REPORT_TIMEOUT_MILLIS) {
            try {
                apiClient.send(ApiEndpoint.post("/v1/share-events", body = body))
            } catch (e: DomainError) {
                // Fire and forget.
            }
        }
    }
}
