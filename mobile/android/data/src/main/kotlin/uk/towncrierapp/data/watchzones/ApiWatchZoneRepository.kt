package uk.towncrierapp.data.watchzones

import kotlinx.coroutines.CancellationException
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.data.api.ApiEndpoint
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneBoundary
import uk.towncrierapp.domain.watchzones.WatchZoneBoundaryResult
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.domain.watchzones.WatchZoneRepository
import uk.towncrierapp.domain.watchzones.WorkFilterUpdate

/**
 * `WatchZoneRepository` over the Town Crier API. `create`/`update`/`delete`
 * discard their response bodies via [ApiClient.requestBytes]; the caller
 * reloads the list afterwards.
 */
public class ApiWatchZoneRepository(
    private val apiClient: ApiClient,
    private val json: Json = Json { ignoreUnknownKeys = true },
) : WatchZoneRepository {
    override suspend fun zones(): List<WatchZone> =
        apiClient
            .request(ApiEndpoint.get("/v1/me/watch-zones"), ListWatchZonesResponseDto.serializer())
            .zones
            // A malformed individual zone is skipped rather than failing the
            // whole list.
            .mapNotNull { dto -> runCatchingDomainInvariant { dto.toDomain() } }

    override suspend fun create(zone: WatchZone) {
        val body = json.encodeToString(CreateWatchZoneRequestDto.serializer(), zone.toCreateRequestDto())
        try {
            apiClient.requestBytes(ApiEndpoint.post("/v1/me/watch-zones", body = body))
        } catch (e: CancellationException) {
            throw e
        } catch (e: DomainError) {
            throw e.normalisedForCreateQuota()
        }
    }

    override suspend fun update(
        zone: WatchZone,
        workFilter: WorkFilterUpdate,
    ) {
        val body = json.encodeToString(UpdateWatchZoneRequestDto.serializer(), zone.toUpdateRequestDto(workFilter))
        try {
            apiClient.requestBytes(ApiEndpoint.patch("/v1/me/watch-zones/${zone.id.value}", body = body))
        } catch (e: DomainError.NotFound) {
            throw DomainError.Unexpected("Watch zone not found", cause = e)
        }
    }

    @Suppress("SwallowedException")
    override suspend fun delete(id: WatchZoneId) {
        try {
            apiClient.requestBytes(ApiEndpoint.delete("/v1/me/watch-zones/${id.value}"))
        } catch (e: CancellationException) {
            throw e
        } catch (e: DomainError.NotFound) {
            // Idempotent delete — already gone counts as success.
        }
    }
}

// A plain-prose 403 on create is the zone quota; a 403 that names its tier keeps it.
private fun DomainError.normalisedForCreateQuota(): DomainError =
    if (this is DomainError.ServerError && status == 403) DomainError.InsufficientEntitlement("personal") else this

@Suppress("SwallowedException")
// A domain-invariant violation (e.g. an out-of-range legacy coordinate, or a
// malformed/invalid boundary — GeoJsonPolygonDto.toDomain() throws
// IllegalArgumentException for the latter, since WatchZoneBoundary.of()
// itself returns a sealed result rather than throwing) skips just that item
// rather than failing the whole call — routine for old data, not a
// diagnostic-worthy failure the caller needs the original cause for.
private inline fun <T> runCatchingDomainInvariant(block: () -> T): T? =
    try {
        block()
    } catch (e: IllegalArgumentException) {
        null
    }

@Serializable
internal data class ListWatchZonesResponseDto(
    val zones: List<WatchZoneDto>,
)

@Serializable
internal data class WatchZoneDto(
    val id: String,
    val name: String,
    val latitude: Double,
    val longitude: Double,
    val radiusMetres: Double,
    val authorityId: Int = 0,
    // Absent on legacy zones created before these flags existed — default to
    // true so those zones keep receiving every alert.
    val pushEnabled: Boolean = true,
    val emailInstantEnabled: Boolean = true,
    // null for a circle zone, and absent on responses predating this field
    // (older API, or a legacy circle-only zone) — both hydrate to null.
    val boundary: GeoJsonPolygonDto? = null,
    val workTags: List<String>? = null,
    val workTagGroups: List<String>? = null,
    val paused: Boolean = false,
)

@Serializable
internal data class CreateWatchZoneRequestDto(
    val name: String,
    val latitude: Double,
    val longitude: Double,
    val radiusMetres: Double,
    val pushEnabled: Boolean,
    val emailInstantEnabled: Boolean,
    val boundary: GeoJsonPolygonDto? = null,
    val workTags: List<String>? = null,
    val workTagGroups: List<String>? = null,
)

/**
 * Do not give [boundary] a default: the server's PATCH treats an absent key as
 * "leave untouched" and an explicit `null` as "revert to circle", and
 * kotlinx.serialization omits a property that equals its default. [workTags] and
 * [workTagGroups] rely on that: `null` omits the key, which keeps the stored filter, and `[]` clears it.
 */
@Serializable
internal data class UpdateWatchZoneRequestDto(
    val name: String,
    val latitude: Double,
    val longitude: Double,
    val radiusMetres: Double,
    val pushEnabled: Boolean,
    val emailInstantEnabled: Boolean,
    val boundary: GeoJsonPolygonDto?,
    val workTags: List<String>? = null,
    val workTagGroups: List<String>? = null,
)

/**
 * The wire shape of a custom-shape watch zone boundary: a GeoJSON Polygon
 * with a single outer ring, first vertex repeated last to close it.
 * `coordinates` is `[ring][vertex][longitude, latitude]`, GeoJSON's (lon, lat)
 * ordering.
 *
 * [type] deliberately has no default: this class is always constructed with
 * `type = "Polygon"` (see [toGeoJsonDto]), and with `encodeDefaults = false`
 * (this repository's shared `Json` instance), a property left at its
 * default value is omitted from the encoded JSON entirely — which would
 * silently drop `type` from every outgoing boundary.
 */
@Serializable
internal data class GeoJsonPolygonDto(
    val type: String,
    val coordinates: List<List<List<Double>>>,
)

internal fun WatchZoneDto.toDomain(): WatchZone =
    WatchZone(
        id = WatchZoneId(id),
        name = name,
        centre = Coordinate(latitude, longitude),
        radiusMetres = radiusMetres,
        authorityId = authorityId,
        pushEnabled = pushEnabled,
        emailInstantEnabled = emailInstantEnabled,
        boundary = boundary?.toDomain(),
        workTags = workTags.orEmpty(),
        workTagGroups = workTagGroups.orEmpty(),
        paused = paused,
    )

internal fun WatchZone.toCreateRequestDto(): CreateWatchZoneRequestDto {
    // The server takes the two lists as one filter: both keys or neither.
    val hasFilter = workTags.isNotEmpty() || workTagGroups.isNotEmpty()
    return CreateWatchZoneRequestDto(
        name = name,
        latitude = centre.latitude,
        longitude = centre.longitude,
        radiusMetres = radiusMetres,
        pushEnabled = pushEnabled,
        emailInstantEnabled = emailInstantEnabled,
        boundary = boundary?.toGeoJsonDto(),
        workTags = workTags.takeIf { hasFilter },
        workTagGroups = workTagGroups.takeIf { hasFilter },
    )
}

internal fun WatchZone.toUpdateRequestDto(workFilter: WorkFilterUpdate): UpdateWatchZoneRequestDto {
    val filter = workFilter as? WorkFilterUpdate.Set
    return UpdateWatchZoneRequestDto(
        name = name,
        latitude = centre.latitude,
        longitude = centre.longitude,
        radiusMetres = radiusMetres,
        pushEnabled = pushEnabled,
        emailInstantEnabled = emailInstantEnabled,
        boundary = boundary?.toGeoJsonDto(),
        workTags = filter?.tags,
        workTagGroups = filter?.groups,
    )
}

/**
 * Decodes the wire GeoJSON polygon into a validated domain
 * [WatchZoneBoundary]. Defensive shape checks mirror iOS
 * `GeoJSONPolygon.toDomain()`: [GeoJsonPolygonDto.type] must be `"Polygon"`,
 * [GeoJsonPolygonDto.coordinates] must have exactly one (outer) ring, and
 * each vertex must be a `[longitude, latitude]` pair — GeoJSON is lon-first,
 * [Coordinate]'s constructor is lat-first, so the pair is swapped here.
 * Throws [IllegalArgumentException] for any shape violation, an
 * out-of-range [Coordinate], or a non-[WatchZoneBoundaryResult.Valid]
 * [WatchZoneBoundary.of] result — [WatchZoneBoundary.of] itself returns a
 * sealed result rather than throwing (it's user-input validation, not a
 * programmer-error invariant), so this function bridges that into the same
 * exception [runCatchingDomainInvariant] already catches for every other
 * malformed-legacy-data case.
 */
private fun GeoJsonPolygonDto.toDomain(): WatchZoneBoundary {
    require(type == "Polygon") { "boundary type must be \"Polygon\", was \"$type\"" }
    require(coordinates.size == 1) { "boundary must have exactly one ring, had ${coordinates.size}" }
    val vertices =
        coordinates.single().map { vertex ->
            require(vertex.size == 2) { "boundary vertex must be [longitude, latitude], was $vertex" }
            Coordinate(latitude = vertex[1], longitude = vertex[0])
        }
    return when (val result = WatchZoneBoundary.of(vertices)) {
        is WatchZoneBoundaryResult.Valid -> result.boundary
        else -> throw IllegalArgumentException("invalid watch zone boundary: $result")
    }
}

/**
 * Encodes a validated domain [WatchZoneBoundary] into the wire GeoJSON
 * shape. [WatchZoneBoundary.vertices] is already the closed ring (first
 * vertex repeated last) — not re-closed here.
 */
private fun WatchZoneBoundary.toGeoJsonDto(): GeoJsonPolygonDto =
    GeoJsonPolygonDto(
        type = "Polygon",
        coordinates = listOf(vertices.map { listOf(it.longitude, it.latitude) }),
    )
