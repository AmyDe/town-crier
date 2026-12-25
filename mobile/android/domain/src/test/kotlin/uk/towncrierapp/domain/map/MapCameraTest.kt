package uk.towncrierapp.domain.map

import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.aWatchZone
import kotlin.math.abs
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull
import kotlin.test.assertTrue

class MapCameraTest {
    private val phone = MapSize(widthDp = 411.0, heightDp = 700.0)

    @Test
    fun `a viewport one world tile wide fits a 256dp map at zoom 0`() {
        val view = MapViewport(west = -180.0, south = -1.0, east = 180.0, north = 1.0).cameraFor(MapSize(256.0, 256.0))

        assertClose(0.0, view.zoom)
    }

    @Test
    fun `the camera shows the whole framed viewport, tight in one direction`() {
        for (size in listOf(phone, MapSize(widthDp = 900.0, heightDp = 300.0))) {
            val framing = aWatchZone(radiusMetres = 2_000.0).area.framing

            val visible = framing.cameraFor(size).visibleViewport(size)

            assertTrue(visible.west <= framing.west + 1e-9 && visible.east >= framing.east - 1e-9)
            assertTrue(visible.south <= framing.south + 1e-9 && visible.north >= framing.north - 1e-9)
            val widthRatio = (visible.east - visible.west) / (framing.east - framing.west)
            val heightRatio = (visible.north - visible.south) / (framing.north - framing.south)
            assertTrue(abs(minOf(widthRatio, heightRatio) - 1.0) < 0.001, "was $widthRatio by $heightRatio")
        }
    }

    @Test
    fun `the zoom sent to the server comes from the visible span, not the camera zoom`() {
        val view = CameraView(Coordinate(52.2, 0.12), zoom = 14.0)

        assertEquals(13, view.visibleViewport(phone).zoom)
    }

    @Test
    fun `a zoomed out view stays within the longitude range`() {
        val visible = CameraView(Coordinate(52.2, 0.12), zoom = 0.0).visibleViewport(phone)

        assertEquals(-180.0, visible.west)
        assertEquals(180.0, visible.east)
    }

    @Test
    fun `tapping a bubble goes one zoom level in, centred on the bubble`() {
        val target = Coordinate(52.3, 0.2)

        val zoomed = CameraView(Coordinate(52.2, 0.12), zoom = 12.4).zoomedInto(target)

        assertEquals(CameraView(target, zoom = 13.4), zoomed)
    }

    @Test
    fun `zooming stops at the closest level the map has`() {
        val zoomed = CameraView(Coordinate(52.2, 0.12), zoom = 20.6).zoomedInto(Coordinate(52.2, 0.12))

        assertEquals(21.0, zoomed.zoom)
    }

    @Test
    fun `an area is framed once the map has a size`() {
        val area = aWatchZone().area

        val framing = framingFor(area, key = "a", framedKey = null, size = phone)!!

        assertEquals("a", framing.key)
        assertEquals(area.framing.cameraFor(phone), framing.view)
    }

    @Test
    fun `the camera does not move before the map has a size`() {
        val area = aWatchZone().area

        assertNull(framingFor(area, key = "a", framedKey = null, size = null))
        assertNull(framingFor(area, key = "a", framedKey = null, size = MapSize(0.0, 700.0)))
    }

    @Test
    fun `an area that is already framed leaves the camera where the user put it`() {
        assertNull(framingFor(aWatchZone().area, key = "a", framedKey = "a", size = phone))
    }

    private fun assertClose(
        expected: Double,
        actual: Double,
    ) = assertTrue(abs(expected - actual) < 1e-6, "expected $expected, was $actual")
}
