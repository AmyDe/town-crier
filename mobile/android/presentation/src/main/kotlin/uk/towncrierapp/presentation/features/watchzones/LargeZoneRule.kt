package uk.towncrierapp.presentation.features.watchzones

import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.LargeZone
import uk.towncrierapp.domain.watchzones.WatchZoneBoundary
import uk.towncrierapp.domain.watchzones.WatchZoneBoundaryResult

/**
 * Whether the zone being edited is large: the radius in circle mode, the
 * drawn polygon in custom mode (false until the vertices form a valid boundary).
 */
internal fun isLargeZone(
    shapeMode: WatchZoneShapeMode,
    radiusMetres: Float,
    polygonVertices: List<Coordinate>,
): Boolean =
    when (shapeMode) {
        WatchZoneShapeMode.CIRCLE -> {
            LargeZone.isLarge(radiusMetres.toDouble())
        }

        WatchZoneShapeMode.CUSTOM -> {
            when (val result = WatchZoneBoundary.of(polygonVertices)) {
                is WatchZoneBoundaryResult.Valid -> LargeZone.isLarge(result.boundary)
                else -> false
            }
        }
    }
