package uk.towncrierapp.domain.map

import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.WatchZoneBoundary
import uk.towncrierapp.domain.watchzones.WatchZoneBoundaryResult
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.domain.watchzones.aWatchZone
import kotlin.math.abs
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

class ZoneAreaTest {
    private val triangle = listOf(Coordinate(51.50, -0.10), Coordinate(51.51, -0.09), Coordinate(51.50, -0.09))
    private val boundary = (WatchZoneBoundary.of(triangle) as WatchZoneBoundaryResult.Valid).boundary

    private fun fitting(vararg vertices: Coordinate) = MapViewport.fitting(vertices.toList())

    @Test
    fun `no vertices fit no viewport`() {
        assertNull(MapViewport.fitting(emptyList()))
    }

    @Test
    fun `a polygon is framed by its bounding box widened by 30 percent`() {
        val viewport =
            fitting(
                Coordinate(51.50, -0.10),
                Coordinate(51.51, -0.10),
                Coordinate(51.51, -0.09),
                Coordinate(51.50, -0.09),
            )!!

        assertClose(51.4985, viewport.south)
        assertClose(51.5115, viewport.north)
        assertClose(-0.1015, viewport.west)
        assertClose(-0.0885, viewport.east)
    }

    @Test
    fun `a single vertex gets the minimum span`() {
        val viewport = fitting(Coordinate(51.50, -0.10))!!

        assertClose(0.006, viewport.north - viewport.south)
        assertClose(0.006, viewport.east - viewport.west)
        assertClose(51.50, (viewport.north + viewport.south) / 2)
    }

    @Test
    fun `a tight cluster of vertices gets the minimum span`() {
        val viewport = fitting(Coordinate(51.5, -0.1), Coordinate(51.50002, -0.10002))!!

        assertClose(0.006, viewport.north - viewport.south)
        assertClose(0.006, viewport.east - viewport.west)
    }

    @Test
    fun `a circle zone is framed at two and a half times its radius and drawn as a circle`() {
        val zone = aWatchZone(radiusMetres = 1_000.0)

        assertEquals(MapViewport.initial(zone.centre, 1_000.0).first, zone.area.framing)
        assertEquals(ZoneOutline.Circle(zone.centre, 1_000.0), zone.area.outline)
    }

    @Test
    fun `a custom shape zone is framed and drawn from its boundary`() {
        val zone = aWatchZone(boundary = boundary)

        assertEquals(MapViewport.fitting(boundary.vertices), zone.area.framing)
        assertEquals(ZoneOutline.Polygon(boundary.vertices), zone.area.outline)
    }

    @Test
    fun `renaming a zone or changing its alerts keeps the same framing key`() {
        assertEquals(
            aWatchZone(name = "Home").framingKey,
            aWatchZone(name = "Office", pushEnabled = false).framingKey,
        )
    }

    @Test
    fun `another zone, or a new centre, radius or shape, changes the framing key`() {
        val key = aWatchZone().framingKey

        assertNotEquals(key, aWatchZone(id = WatchZoneId("wz-2")).framingKey)
        assertNotEquals(key, aWatchZone(centre = Coordinate(53.0, 0.1)).framingKey)
        assertNotEquals(key, aWatchZone(radiusMetres = 600.0).framingKey)
        assertNotEquals(key, aWatchZone(boundary = boundary).framingKey)
    }

    private fun assertClose(
        expected: Double,
        actual: Double,
    ) = assertTrue(abs(expected - actual) < 1e-6, "expected $expected, was $actual")
}
