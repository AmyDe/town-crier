package uk.towncrierapp.data.anonymous

import kotlinx.serialization.Serializable
import uk.towncrierapp.data.api.AnonymousApiClient
import uk.towncrierapp.data.api.ApiEndpoint
import uk.towncrierapp.data.api.HttpTransport
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.PostcodeGeocoder

private const val POSTCODES_IO = "https://api.postcodes.io"

/**
 * Looks a postcode up with postcodes.io from the device, for signed-out screens: our own geocode route needs a
 * session. Throws [DomainError.GeocodingFailed] for anything but a readable answer, or
 * [DomainError.NetworkUnavailable] when nothing came back.
 */
public class PostcodesIoGeocoder(
    transport: HttpTransport,
) : PostcodeGeocoder {
    // Never logs: the request path holds the user's postcode.
    private val client = AnonymousApiClient(POSTCODES_IO, transport)

    @Suppress("SwallowedException")
    override suspend fun geocode(postcode: String): Coordinate =
        try {
            val result =
                client
                    .request(ApiEndpoint.get("/postcodes/${postcode.trim()}"), PostcodesIoDto.serializer())
                    .result
            Coordinate(result.latitude, result.longitude)
        } catch (e: DomainError.NetworkUnavailable) {
            throw e
        } catch (e: DomainError) {
            throw DomainError.GeocodingFailed(postcode)
        } catch (e: IllegalArgumentException) {
            throw DomainError.GeocodingFailed(postcode)
        }
}

@Serializable
private data class PostcodesIoDto(
    val result: PostcodesIoResultDto,
)

@Serializable
private data class PostcodesIoResultDto(
    val latitude: Double,
    val longitude: Double,
)
