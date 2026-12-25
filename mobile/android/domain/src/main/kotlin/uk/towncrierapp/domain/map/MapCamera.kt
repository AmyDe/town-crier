package uk.towncrierapp.domain.map

import uk.towncrierapp.domain.watchzones.Coordinate
import kotlin.math.PI
import kotlin.math.atan
import kotlin.math.exp
import kotlin.math.ln
import kotlin.math.log2
import kotlin.math.tan

// A Web Mercator map is one 256dp tile wide at zoom 0, and doubles with each level.
private const val TILE_DP = 256.0
private const val MAX_CAMERA_ZOOM = 21.0
private const val MAX_LONGITUDE = 180.0
private const val FULL_CIRCLE_DEGREES = 360.0

/** The part of a map the user can see, in density-independent pixels. */
public data class MapSize(
    public val widthDp: Double,
    public val heightDp: Double,
) {
    internal val hasArea: Boolean get() = widthDp > 0 && heightDp > 0
}

/** Where a north-up, untilted camera looks: its [centre] and Web Mercator [zoom]. */
public data class CameraView(
    public val centre: Coordinate,
    public val zoom: Double,
) {
    /** The ground a map of [size] shows from here. */
    public fun visibleViewport(size: MapSize): MapViewport {
        val worldDp = TILE_DP * Math.pow(2.0, zoom)
        val halfLongitude = size.widthDp / worldDp * FULL_CIRCLE_DEGREES / 2
        val halfY = size.heightDp / worldDp * 2 * PI / 2
        val y = mercatorY(centre.latitude)
        return MapViewport(
            west = (centre.longitude - halfLongitude).coerceAtLeast(-MAX_LONGITUDE),
            south = latitudeAt(y - halfY),
            east = (centre.longitude + halfLongitude).coerceAtMost(MAX_LONGITUDE),
            north = latitudeAt(y + halfY),
        )
    }

    /** One level closer on [target], which halves the visible span. */
    public fun zoomedInto(target: Coordinate): CameraView = CameraView(target, (zoom + 1).coerceAtMost(MAX_CAMERA_ZOOM))
}

/** The closest camera that shows the whole viewport on a map of [size]. */
public fun MapViewport.cameraFor(size: MapSize): CameraView {
    val bottom = mercatorY(south)
    val top = mercatorY(north)
    val widthZoom = log2(size.widthDp * FULL_CIRCLE_DEGREES / (TILE_DP * (east - west)))
    val heightZoom = log2(size.heightDp * 2 * PI / (TILE_DP * (top - bottom)))
    return CameraView(
        centre = Coordinate(latitudeAt((top + bottom) / 2), (west + east) / 2),
        zoom = minOf(widthZoom, heightZoom).coerceIn(0.0, MAX_CAMERA_ZOOM),
    )
}

/** A camera move onto an area, and the [key] to remember once it is made. */
public data class Framing(
    public val key: String,
    public val view: CameraView,
)

/**
 * The move that frames [area], or `null` when the camera must stay where it is: the area is already framed under
 * [framedKey], or the map has no size yet.
 */
public fun framingFor(
    area: ZoneArea,
    key: String,
    framedKey: String?,
    size: MapSize?,
): Framing? {
    if (key == framedKey || size?.hasArea != true) return null
    return Framing(key, area.framing.cameraFor(size))
}

private fun mercatorY(latitude: Double): Double = ln(tan(PI / 4 + Math.toRadians(latitude) / 2))

private fun latitudeAt(mercatorY: Double): Double = Math.toDegrees(2 * atan(exp(mercatorY)) - PI / 2)
