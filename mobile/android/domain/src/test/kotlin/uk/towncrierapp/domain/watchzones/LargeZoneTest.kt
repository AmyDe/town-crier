package uk.towncrierapp.domain.watchzones

import org.junit.jupiter.api.Test
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertTrue

class LargeZoneTest {
    private fun aBoundary(
        latitudeSpan: Double,
        longitudeSpan: Double,
    ): WatchZoneBoundary {
        val south = 51.50
        val west = -0.20
        val ring =
            listOf(
                Coordinate(south, west),
                Coordinate(south, west + longitudeSpan),
                Coordinate(south + latitudeSpan, west + longitudeSpan),
                Coordinate(south + latitudeSpan, west),
            )
        return assertIs<WatchZoneBoundaryResult.Valid>(WatchZoneBoundary.of(ring)).boundary
    }

    @Test
    fun `a 2 km circle is not large`() {
        assertFalse(LargeZone.isLarge(radiusMetres = 2_000.0))
    }

    @Test
    fun `a circle just over 2 km is large`() {
        assertTrue(LargeZone.isLarge(radiusMetres = 2_001.0))
    }

    @Test
    fun `a small circle is not large`() {
        assertFalse(LargeZone.isLarge(radiusMetres = 500.0))
    }

    @Test
    fun `a polygon smaller than a 2 km circle is not large`() {
        assertFalse(LargeZone.isLarge(aBoundary(latitudeSpan = 0.03, longitudeSpan = 0.05)))
    }

    @Test
    fun `a polygon larger than a 2 km circle is large`() {
        assertTrue(LargeZone.isLarge(aBoundary(latitudeSpan = 0.04, longitudeSpan = 0.07)))
    }

    @Test
    fun `a circle zone is large by its radius`() {
        assertTrue(aWatchZone(radiusMetres = 2_001.0).isLarge)
        assertFalse(aWatchZone(radiusMetres = 2_000.0).isLarge)
    }

    @Test
    fun `a custom shape zone is large by its area, not by its enclosing radius`() {
        val smallShape = aBoundary(latitudeSpan = 0.03, longitudeSpan = 0.05)

        assertFalse(aWatchZone(radiusMetres = 5_000.0, boundary = smallShape).isLarge)
    }
}
