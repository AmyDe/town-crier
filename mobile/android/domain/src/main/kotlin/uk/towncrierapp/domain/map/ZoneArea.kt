package uk.towncrierapp.domain.map

import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneBoundary

private const val POLYGON_MARGIN_FRACTION = 0.3
private const val MIN_POLYGON_SPAN_DEGREES = 0.006

// The radius whose framing circle spans 1000 m.
private const val FRESH_DRAWING_RADIUS_METRES = 400.0

/** The single overlay that marks an area on a map. */
public sealed interface ZoneOutline {
    public data class Circle(
        public val centre: Coordinate,
        public val radiusMetres: Double,
    ) : ZoneOutline

    /** [vertices] form a closed ring: the last repeats the first. */
    public data class Polygon(
        public val vertices: List<Coordinate>,
    ) : ZoneOutline
}

/** The ground a map frames and outlines: a circle, or a custom shape when [boundary] is set. */
public data class ZoneArea(
    public val centre: Coordinate,
    public val radiusMetres: Double,
    public val boundary: WatchZoneBoundary? = null,
) {
    public val outline: ZoneOutline
        get() =
            boundary?.let { ZoneOutline.Polygon(it.vertices) } ?: ZoneOutline.Circle(centre, radiusMetres)

    /** The view that shows the whole area with a margin. */
    public val framing: MapViewport
        get() =
            boundary?.let { MapViewport.fitting(it.vertices) }
                ?: MapViewport.initial(centre, radiusMetres).first
}

public val WatchZone.area: ZoneArea get() = ZoneArea(centre, radiusMetres, boundary)

/** Changes when the camera has to frame again: another zone, or the same zone over other ground. */
public val WatchZone.framingKey: String
    get() = "${id.value}|$centre|$radiusMetres|${boundary?.vertices}"

/**
 * The bounding box of [vertices], widened by 30% and never narrower than 0.006 degrees, or `null` for no vertices.
 */
public fun MapViewport.Companion.fitting(vertices: List<Coordinate>): MapViewport? {
    if (vertices.isEmpty()) return null
    val latitudes = vertices.map { it.latitude }
    val longitudes = vertices.map { it.longitude }
    val (south, north) = widened(latitudes.min(), latitudes.max())
    val (west, east) = widened(longitudes.min(), longitudes.max())
    return MapViewport(west = west, south = south, east = east, north = north)
}

private fun widened(
    min: Double,
    max: Double,
): Pair<Double, Double> {
    val middle = (min + max) / 2
    val half = maxOf((max - min) * (1 + POLYGON_MARGIN_FRACTION), MIN_POLYGON_SPAN_DEGREES) / 2
    return middle - half to middle + half
}

/** What a drawing map opens on: the [vertices] with a margin, or 1000 m around [centre] before the first point. */
public fun MapViewport.Companion.forDrawing(
    vertices: List<Coordinate>,
    centre: Coordinate,
): MapViewport = fitting(vertices) ?: initial(centre, FRESH_DRAWING_RADIUS_METRES).first
