package uk.towncrierapp.data.watchzones

import kotlinx.serialization.Serializable
import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.data.api.ApiEndpoint
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.PostcodeGeocoder

/** `PostcodeGeocoder` over `GET /v1/geocode/{postcode}`. Throws [DomainError.GeocodingFailed] for an unknown postcode. */
public class ApiPostcodeGeocoder(
    private val apiClient: ApiClient,
) : PostcodeGeocoder {
    override suspend fun geocode(postcode: String): Coordinate {
        val response =
            try {
                apiClient.request(ApiEndpoint.get("/v1/geocode/${postcode.trim()}"), GeocodeResponseDto.serializer())
            } catch (
                @Suppress("SwallowedException") e: DomainError.NotFound,
            ) {
                throw DomainError.GeocodingFailed(postcode)
            }
        return Coordinate(response.coordinates.latitude, response.coordinates.longitude)
    }
}

@Serializable
internal data class GeocodeResponseDto(
    val coordinates: CoordinatesDto,
)

@Serializable
internal data class CoordinatesDto(
    val latitude: Double,
    val longitude: Double,
)
