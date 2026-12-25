package uk.towncrierapp.domain.anonymous

import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.watchzones.Coordinate

class FakePublicApplicationRepository : PublicApplicationRepository {
    var nearbyResult: List<PlanningApplication> = emptyList()
    var clusterResult: List<PublicCluster> = emptyList()
    val bySlugResults = mutableMapOf<String, PlanningApplication>()
    var failWith: DomainError? = null

    /** Answers [nearby] instead of [nearbyResult], so that a test can hold a read open. */
    var nearbyAnswer: (suspend (Coordinate) -> List<PlanningApplication>)? = null

    val nearbyCalls = mutableListOf<Pair<Coordinate, Double>>()
    val clusterCalls = mutableListOf<ClusterCall>()
    val bySlugCalls = mutableListOf<Pair<String, String>>()

    data class ClusterCall(
        val centre: Coordinate,
        val radiusMetres: Double,
        val viewport: MapViewport,
        val zoom: Int,
    )

    override suspend fun nearby(
        centre: Coordinate,
        radiusMetres: Double,
    ): List<PlanningApplication> {
        nearbyCalls += centre to radiusMetres
        failWith?.let { throw it }
        return nearbyAnswer?.invoke(centre) ?: nearbyResult
    }

    override suspend fun clusters(
        centre: Coordinate,
        radiusMetres: Double,
        viewport: MapViewport,
        zoom: Int,
    ): List<PublicCluster> {
        clusterCalls += ClusterCall(centre, radiusMetres, viewport, zoom)
        failWith?.let { throw it }
        return clusterResult
    }

    override suspend fun bySlug(
        authoritySlug: String,
        ref: String,
        linkCode: String?,
    ): PlanningApplication {
        bySlugCalls += authoritySlug to ref
        failWith?.let { throw it }
        return bySlugResults[ref] ?: throw DomainError.NotFound
    }
}
