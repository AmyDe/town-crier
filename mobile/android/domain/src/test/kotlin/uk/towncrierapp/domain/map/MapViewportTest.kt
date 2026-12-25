package uk.towncrierapp.domain.map

import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.watchzones.Coordinate
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

class MapViewportTest {
    @Test
    fun `queryValue is a well-ordered west,south,east,north bbox string`() {
        val viewport = MapViewport(west = -0.14, south = 51.49, east = -0.10, north = 51.52)

        assertEquals("-0.14,51.49,-0.1,51.52", viewport.queryValue)
    }

    @Test
    fun `slippyZoom is 20 for a zero or negative span`() {
        assertEquals(20, MapViewport.slippyZoom(0.0))
        assertEquals(20, MapViewport.slippyZoom(-1.0))
    }

    @Test
    fun `slippyZoom is log2(360 divided by span), clamped to the 0 to 20 range`() {
        assertEquals(0, MapViewport.slippyZoom(360.0))
        assertEquals(10, MapViewport.slippyZoom(360.0 / 1024))
        assertEquals(20, MapViewport.slippyZoom(0.000001))
    }

    @Test
    fun `initial derives a viewport spanning 2point5x the radius, centred on the zone`() {
        val centre = Coordinate(latitude = 0.0, longitude = 0.0)

        val (viewport, _) = MapViewport.initial(centre, radiusMetres = 1000.0)

        val expectedHalfSpanDeg = (1000.0 * 2.5 / 2) / 111_320.0
        assertApprox(-expectedHalfSpanDeg, viewport.west)
        assertApprox(expectedHalfSpanDeg, viewport.east)
        assertApprox(-expectedHalfSpanDeg, viewport.south)
        assertApprox(expectedHalfSpanDeg, viewport.north)
    }

    @Test
    fun `initial rejects a zero, negative, or non-finite radius rather than building a degenerate viewport`() {
        val centre = Coordinate(latitude = 0.0, longitude = 0.0)

        assertFailsWith<IllegalArgumentException> { MapViewport.initial(centre, radiusMetres = 0.0) }
        assertFailsWith<IllegalArgumentException> { MapViewport.initial(centre, radiusMetres = -1.0) }
        assertFailsWith<IllegalArgumentException> { MapViewport.initial(centre, radiusMetres = Double.NaN) }
        assertFailsWith<IllegalArgumentException> {
            MapViewport.initial(
                centre,
                radiusMetres = Double.POSITIVE_INFINITY,
            )
        }
    }
}

// kotlin.test has no built-in tolerance overload for Double equality; this
// local helper keeps the floating-point comparisons above readable.
private fun assertApprox(
    expected: Double,
    actual: Double,
    absoluteTolerance: Double = 1e-9,
) {
    kotlin.test.assertTrue(
        kotlin.math.abs(expected - actual) <= absoluteTolerance,
        "expected $expected to be within $absoluteTolerance of $actual",
    )
}
