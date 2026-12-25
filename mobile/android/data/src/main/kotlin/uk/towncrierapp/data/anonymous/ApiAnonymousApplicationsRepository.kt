package uk.towncrierapp.data.anonymous

import kotlinx.serialization.builtins.ListSerializer
import uk.towncrierapp.data.api.AnonymousApiClient
import uk.towncrierapp.data.api.ApiEndpoint
import uk.towncrierapp.data.applications.ApplicationDetailDto
import uk.towncrierapp.data.applications.MapClusterDto
import uk.towncrierapp.data.applications.toDomain
import uk.towncrierapp.data.applications.toDomainOrNull
import uk.towncrierapp.domain.anonymous.PublicApplicationRepository
import uk.towncrierapp.domain.anonymous.PublicCluster
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.watchzones.Coordinate

private const val PAGE_SIZE = 200

public class ApiAnonymousApplicationsRepository(
    private val client: AnonymousApiClient,
) : PublicApplicationRepository {
    override suspend fun nearby(
        centre: Coordinate,
        radiusMetres: Double,
    ): List<PlanningApplication> {
        val query = circle(centre, radiusMetres) + listOf("limit" to PAGE_SIZE.toString(), "sort" to "recent")
        return client
            .request(
                ApiEndpoint.get("/v1/applications/near-point", query),
                ListSerializer(ApplicationDetailDto.serializer()),
                retriesOnce = true,
            ).map { it.toDomain() }
    }

    override suspend fun clusters(
        centre: Coordinate,
        radiusMetres: Double,
        viewport: MapViewport,
        zoom: Int,
    ): List<PublicCluster> {
        val query = circle(centre, radiusMetres) + listOf("bbox" to viewport.queryValue, "zoom" to zoom.toString())
        return client
            .request(
                ApiEndpoint.get("/v1/applications/clusters", query),
                ListSerializer(MapClusterDto.serializer()),
            ).mapNotNull { it.toPublicClusterOrNull() }
    }

    override suspend fun bySlug(
        authoritySlug: String,
        ref: String,
        linkCode: String?,
    ): PlanningApplication =
        client
            // The client takes path segments as already encoded, so a literal "%" has to be escaped here.
            .request(
                ApiEndpoint.get(
                    "/v1/applications/by-slug/$authoritySlug/${ref.replace("%", "%25")}",
                    query = listOfNotNull(linkCode?.let { "s" to it }),
                ),
                ApplicationDetailDto.serializer(),
            ).toDomain()

    private fun circle(
        centre: Coordinate,
        radiusMetres: Double,
    ) = listOf(
        "lat" to centre.latitude.toString(),
        "lng" to centre.longitude.toString(),
        "radius" to radiusMetres.toString(),
    )
}

private fun MapClusterDto.toPublicClusterOrNull(): PublicCluster? {
    val cluster = toDomainOrNull() ?: return null
    val slugs =
        (listOfNotNull(applicationId) + applicationIds)
            .mapNotNull { member ->
                member.authoritySlug?.takeIf { it.isNotEmpty() }?.let { member.toDomain() to it }
            }.toMap()
    return PublicCluster(cluster, slugs)
}
