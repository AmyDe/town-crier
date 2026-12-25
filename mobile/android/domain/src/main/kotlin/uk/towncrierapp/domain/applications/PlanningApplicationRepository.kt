package uk.towncrierapp.domain.applications

import uk.towncrierapp.domain.map.MapCluster
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.watchzones.WatchZoneId

public interface PlanningApplicationRepository {
    /** A page of [zoneId]'s applications under [sort]/[filter]; `cursor == null` requests the first page. */
    public suspend fun applications(
        zoneId: WatchZoneId,
        sort: ApplicationSortOrder,
        filter: ApplicationFilter = ApplicationFilter.All,
        cursor: String? = null,
    ): ApplicationPage

    /** By-id detail fetch (authed) — [authority] is the decimal area id. */
    public suspend fun detail(
        authority: String,
        name: String,
    ): PlanningApplication

    /**
     * By-slug detail fetch for an inbound share link (`/a/{authoritySlug}/{ref...}`).
     * [ref] is the full area-prefixed PlanIt name, slashes preserved.
     */
    public suspend fun detailBySlug(
        authoritySlug: String,
        ref: String,
    ): PlanningApplication

    /**
     * Cluster cells for [zoneId]'s current map viewport at [zoom]. [status] filters on the raw
     * `app_state` value; `null` means no filter. There is no unread filter.
     */
    public suspend fun fetchClusters(
        zoneId: WatchZoneId,
        viewport: MapViewport,
        zoom: Int,
        status: ApplicationStatus? = null,
    ): List<MapCluster>
}
