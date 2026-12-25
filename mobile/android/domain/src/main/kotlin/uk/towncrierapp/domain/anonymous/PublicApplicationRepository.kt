package uk.towncrierapp.domain.anonymous

import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.map.MapCluster
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.watchzones.Coordinate

/** A map cell from the public endpoint, with the authority slug of each member that has one. */
public data class PublicCluster(
    public val cluster: MapCluster,
    public val slugs: Map<PlanningApplicationId, String>,
)

/** The reads that need no account. */
public interface PublicApplicationRepository {
    /** One page of the newest applications around [centre], in the server's order. */
    public suspend fun nearby(
        centre: Coordinate,
        radiusMetres: Double,
    ): List<PlanningApplication>

    public suspend fun clusters(
        centre: Coordinate,
        radiusMetres: Double,
        viewport: MapViewport,
        zoom: Int,
    ): List<PublicCluster>

    /** [ref] is the bare case reference, which may hold slashes. Throws `DomainError.NotFound` if there is none. */
    public suspend fun bySlug(
        authoritySlug: String,
        ref: String,
        linkCode: String? = null,
    ): PlanningApplication
}
