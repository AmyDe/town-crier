package uk.towncrierapp.data.sharing

import kotlinx.serialization.json.buildJsonObject
import kotlinx.serialization.json.put
import uk.towncrierapp.data.api.AnonymousApiClient
import uk.towncrierapp.data.api.ApiEndpoint
import uk.towncrierapp.domain.applications.ShareDestination
import uk.towncrierapp.domain.applications.ShareEventReporter
import uk.towncrierapp.domain.auth.DomainError

public class ApiShareEventReporter(
    private val apiClient: AnonymousApiClient,
) : ShareEventReporter {
    @Suppress("SwallowedException") // A lost total is not worth telling the user about.
    override suspend fun report(destination: ShareDestination) {
        val body = buildJsonObject { put("destination", destination.wireValue) }.toString()
        try {
            apiClient.send(ApiEndpoint.post("/v1/share-events", body = body))
        } catch (e: DomainError) {
            // Fire and forget.
        }
    }
}
