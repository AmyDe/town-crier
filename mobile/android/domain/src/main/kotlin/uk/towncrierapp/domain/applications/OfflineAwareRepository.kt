package uk.towncrierapp.domain.applications

import kotlinx.coroutines.CancellationException
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.map.MapCluster
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.watchzones.WatchZoneId
import java.time.Clock
import java.time.Duration

/**
 * A 900s TTL read-through cache for [remote]'s first-page (`cursor == null`) fetch, keyed by
 * [WatchZoneId] alone regardless of sort or filter; continuation fetches bypass it.
 *
 * Any [DomainError] from [remote], not just [DomainError.NetworkUnavailable], falls back to a
 * cached entry however stale; with none cached, the original error propagates unchanged.
 */
public class OfflineAwareRepository(
    private val remote: PlanningApplicationRepository,
    private val cache: ApplicationCacheStore,
    private val clock: Clock = Clock.systemUTC(),
) : PlanningApplicationRepository {
    override suspend fun applications(
        zoneId: WatchZoneId,
        sort: ApplicationSortOrder,
        filter: ApplicationFilter,
        cursor: String?,
    ): ApplicationPage {
        if (cursor != null) return remote.applications(zoneId, sort, filter, cursor)

        val cached = cache.get(zoneId)
        if (cached != null && isFresh(cached)) return cached.page

        return try {
            val page = remote.applications(zoneId, sort, filter, cursor = null)
            cache.put(zoneId, CachedApplicationPage(page, cachedAt = clock.instant()))
            page
        } catch (e: CancellationException) {
            throw e
        } catch (e: DomainError) {
            cached?.page ?: throw e
        }
    }

    override suspend fun detail(
        authority: String,
        name: String,
    ): PlanningApplication = remote.detail(authority, name)

    override suspend fun detailBySlug(
        authoritySlug: String,
        ref: String,
    ): PlanningApplication = remote.detailBySlug(authoritySlug, ref)

    // Deliberately uncached: clusters are keyed by bbox/zoom/status, unlike the zone-only page cache.
    override suspend fun fetchClusters(
        zoneId: WatchZoneId,
        viewport: MapViewport,
        zoom: Int,
        status: ApplicationStatus?,
    ): List<MapCluster> = remote.fetchClusters(zoneId, viewport, zoom, status)

    private fun isFresh(cached: CachedApplicationPage): Boolean =
        Duration.between(cached.cachedAt, clock.instant()) < TTL

    public companion object {
        public val TTL: Duration = Duration.ofSeconds(900)
    }
}
