package uk.towncrierapp.domain.anonymous

import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.Postcode

fun anAnonymousArea(
    id: String = "area-1",
    name: String = "CB1 2AD",
    postcode: String = "CB1 2AD",
    centre: Coordinate = Coordinate(52.2, 0.12),
    radiusMetres: Double = 1_500.0,
): AnonymousArea =
    AnonymousArea(
        id = id,
        name = name,
        postcode = checkNotNull(Postcode.parse(postcode)),
        centre = centre,
        radiusMetres = radiusMetres,
    )
