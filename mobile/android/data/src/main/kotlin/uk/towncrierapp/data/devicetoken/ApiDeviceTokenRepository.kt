package uk.towncrierapp.data.devicetoken

import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.data.api.ApiEndpoint
import uk.towncrierapp.domain.devicetoken.DeviceTokenRepository

private const val PATH = "/v1/me/device-token"

public class ApiDeviceTokenRepository(
    private val apiClient: ApiClient,
) : DeviceTokenRepository {
    override suspend fun register(token: String) {
        val body = Json.encodeToString(RegisterTokenDto.serializer(), RegisterTokenDto(token, "Android"))
        apiClient.requestBytes(ApiEndpoint.put(PATH, body = body))
    }

    override suspend fun remove(token: String) {
        val body = Json.encodeToString(RemoveTokenDto.serializer(), RemoveTokenDto(token))
        apiClient.requestBytes(ApiEndpoint.delete(PATH, body = body))
    }
}

@Serializable
internal data class RegisterTokenDto(
    val token: String,
    val platform: String,
)

@Serializable
internal data class RemoveTokenDto(
    val token: String,
)
