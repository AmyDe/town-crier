package uk.towncrierapp.domain.anonymous

import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.Postcode
import kotlin.math.abs

/** The one area a signed-out user browses, held on the device only. */
public data class AnonymousArea(
    public val id: String,
    public val name: String,
    public val postcode: Postcode,
    public val centre: Coordinate,
    public val radiusMetres: Double,
) {
    init {
        require(name.isNotBlank()) { "name must not be blank" }
        require(radiusMetres in MIN_RADIUS_METRES..MAX_RADIUS_METRES) { "radius out of range: $radiusMetres" }
    }

    /** True if [point] is this area's centre, to within the precision a stored coordinate keeps. */
    public fun isCentredAt(point: Coordinate): Boolean =
        abs(point.latitude - centre.latitude) <= SAME_CENTRE_DEGREES &&
            abs(point.longitude - centre.longitude) <= SAME_CENTRE_DEGREES

    public companion object {
        private const val SAME_CENTRE_DEGREES = 1e-4
        public const val MIN_RADIUS_METRES: Double = 100.0
        public const val MAX_RADIUS_METRES: Double = 5_000.0
    }
}
