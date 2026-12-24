package uk.towncrierapp.data.versionconfig

import kotlinx.serialization.Serializable
import uk.towncrierapp.data.api.AnonymousApiClient
import uk.towncrierapp.data.api.ApiEndpoint
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.versionconfig.AppVersion
import uk.towncrierapp.domain.versionconfig.VersionConfigService

/** Fetches the minimum supported app version, which must work before the user is authenticated. */
public class ApiVersionConfigService(
    private val client: AnonymousApiClient,
) : VersionConfigService {
    override suspend fun fetchMinimumVersion(): AppVersion {
        val endpoint = ApiEndpoint.get("v1/version-config", listOf("platform" to "android"))
        val dto = client.request(endpoint, VersionConfigDto.serializer())
        return AppVersion.parse(dto.minimumVersion)
            ?: throw DomainError.Unexpected("Invalid version string: ${dto.minimumVersion}")
    }
}

@Serializable
internal data class VersionConfigDto(
    val minimumVersion: String,
)
