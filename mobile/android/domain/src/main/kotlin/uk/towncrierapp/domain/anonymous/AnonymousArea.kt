package uk.towncrierapp.domain.anonymous

import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.Postcode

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

    public companion object {
        public const val MIN_RADIUS_METRES: Double = 100.0
        public const val MAX_RADIUS_METRES: Double = 5_000.0
    }
}
