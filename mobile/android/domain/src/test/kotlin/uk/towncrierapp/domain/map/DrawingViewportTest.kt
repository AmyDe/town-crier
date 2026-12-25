package uk.towncrierapp.domain.map

import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.aCoordinate
import kotlin.math.cos
import kotlin.test.Test
import kotlin.test.assertEquals

class DrawingViewportTest {
    private val centre = aCoordinate()

    @Test
    fun `with no points the drawing map shows 1000 metres around the postcode`() {
        val viewport = MapViewport.forDrawing(emptyList(), centre)

        val metresPerDegree = 111_320.0
        assertEquals(1_000.0, (viewport.north - viewport.south) * metresPerDegree, absoluteTolerance = 1.0)
        assertEquals(
            1_000.0,
            (viewport.east - viewport.west) * metresPerDegree * cos(Math.toRadians(centre.latitude)),
            absoluteTolerance = 1.0,
        )
    }

    @Test
    fun `with points the drawing map fits them with a margin`() {
        val points = listOf(Coordinate(52.20, 0.10), Coordinate(52.30, 0.30))

        assertEquals(MapViewport.fitting(points), MapViewport.forDrawing(points, centre))
    }
}
