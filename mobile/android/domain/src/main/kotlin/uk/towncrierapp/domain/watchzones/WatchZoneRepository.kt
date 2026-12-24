package uk.towncrierapp.domain.watchzones

/** Persists and retrieves the user's watch zones. */
public interface WatchZoneRepository {
    /** Returns every watch zone belonging to the current user. */
    public suspend fun zones(): List<WatchZone>

    /**
     * Creates [zone]. Throws
     * [uk.towncrierapp.domain.auth.DomainError.InsufficientEntitlement] when
     * the user has hit their tier's watch-zone quota.
     */
    public suspend fun create(zone: WatchZone)

    /**
     * Updates [zone] in place. Every field is sent except the trade filter, which [workFilter] alone decides;
     * [WatchZone.workTags] and [WatchZone.workTagGroups] on [zone] are not sent.
     */
    public suspend fun update(
        zone: WatchZone,
        workFilter: WorkFilterUpdate = WorkFilterUpdate.Unchanged,
    )

    /** Deletes the zone identified by [id]. Idempotent: deleting an already-absent zone succeeds silently. */
    public suspend fun delete(id: WatchZoneId)
}
