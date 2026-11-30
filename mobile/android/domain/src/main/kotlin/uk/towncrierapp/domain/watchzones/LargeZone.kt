package uk.towncrierapp.domain.watchzones

import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.cos

/**
 * The single rule for when a watch zone counts as "large": its area is
 * strictly greater than that of a 2 km circle. The comparison is strict so a
 * free-tier user pinned at the 2 km cap never sees the large-zone warning.
 * Mirrors iOS `LargeZone` and the web rule.
 */
public object LargeZone {
    private const val EARTH_RADIUS_METRES = 6_371_008.8
    private const val THRESHOLD_RADIUS_METRES = 2_000.0
    private const val AREA_THRESHOLD_SQUARE_METRES = PI * THRESHOLD_RADIUS_METRES * THRESHOLD_RADIUS_METRES

    public fun isLarge(radiusMetres: Double): Boolean = PI * radiusMetres * radiusMetres > AREA_THRESHOLD_SQUARE_METRES

    public fun isLarge(boundary: WatchZoneBoundary): Boolean = areaSquareMetres(boundary) > AREA_THRESHOLD_SQUARE_METRES

    /**
     * Shoelace area on an equirectangular projection about the ring's mean
     * latitude; accurate to about 1% at UK scale.
     */
    private fun areaSquareMetres(boundary: WatchZoneBoundary): Double {
        val ring = boundary.vertices
        val distinct = ring.dropLast(1)
        if (distinct.isEmpty()) return 0.0
        val meanLatitude = distinct.sumOf { it.latitude } / distinct.size
        val yScale = EARTH_RADIUS_METRES * PI / 180
        val xScale = cos(meanLatitude * PI / 180) * yScale
        var twiceArea = 0.0
        for (index in 0 until ring.size - 1) {
            val current = ring[index]
            val next = ring[index + 1]
            twiceArea +=
                (current.longitude * xScale) * (next.latitude * yScale) -
                (next.longitude * xScale) * (current.latitude * yScale)
        }
        return abs(twiceArea) / 2
    }
}
