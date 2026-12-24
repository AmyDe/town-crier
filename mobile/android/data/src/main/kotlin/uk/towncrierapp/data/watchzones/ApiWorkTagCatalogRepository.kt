package uk.towncrierapp.data.watchzones

import kotlinx.serialization.Serializable
import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.data.api.ApiEndpoint
import uk.towncrierapp.domain.watchzones.WorkTag
import uk.towncrierapp.domain.watchzones.WorkTagCatalog
import uk.towncrierapp.domain.watchzones.WorkTagCatalogRepository
import uk.towncrierapp.domain.watchzones.WorkTagGroup

/** [WorkTagCatalogRepository] over `GET /v1/work-tags`, keeping the catalog for the life of the process. */
public class ApiWorkTagCatalogRepository(
    private val apiClient: ApiClient,
) : WorkTagCatalogRepository {
    @Volatile private var cached: WorkTagCatalog? = null

    override suspend fun catalog(bypassCache: Boolean): WorkTagCatalog =
        cached.takeUnless { bypassCache }
            ?: apiClient
                .request(ApiEndpoint.get("/v1/work-tags"), WorkTagCatalogDto.serializer())
                .toDomain()
                .also { cached = it }
}

@Serializable
internal data class WorkTagCatalogDto(
    val version: Int,
    val tags: List<TagDto>,
    val groups: List<GroupDto>,
) {
    @Serializable
    data class TagDto(
        val key: String,
        val label: String,
    )

    @Serializable
    data class GroupDto(
        val key: String,
        val label: String,
        val tags: List<String>,
    )

    fun toDomain(): WorkTagCatalog =
        WorkTagCatalog(
            version = version,
            tags = tags.map { WorkTag(it.key, it.label) },
            groups = groups.map { WorkTagGroup(it.key, it.label, it.tags) },
        )
}
