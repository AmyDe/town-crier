package uk.towncrierapp.domain.watchzones

import uk.towncrierapp.domain.auth.DomainError

/** Hand-written fake for [WatchZoneRepository] — state-based, per testing.md conventions. */
public class FakeWatchZoneRepository(
    public var stored: MutableList<WatchZone> = mutableListOf(),
) : WatchZoneRepository {
    public var zonesFailWith: DomainError? = null
    public var createFailWith: DomainError? = null
    public var updateFailWith: DomainError? = null
    public var deleteFailWith: DomainError? = null

    public var zonesCallCount: Int = 0
    public var beforeZones: suspend () -> Unit = {}
    public var beforeWrite: suspend () -> Unit = {}
    public val createCalls: MutableList<WatchZone> = mutableListOf()
    public val updateCalls: MutableList<WatchZone> = mutableListOf()
    public val workFilterCalls: MutableList<WorkFilterUpdate> = mutableListOf()
    public val deleteCalls: MutableList<WatchZoneId> = mutableListOf()

    override suspend fun zones(): List<WatchZone> {
        zonesCallCount++
        beforeZones()
        zonesFailWith?.let { throw it }
        return stored.toList()
    }

    override suspend fun create(zone: WatchZone) {
        createCalls += zone
        beforeWrite()
        createFailWith?.let { throw it }
        stored += zone
    }

    override suspend fun update(
        zone: WatchZone,
        workFilter: WorkFilterUpdate,
    ) {
        updateCalls += zone
        beforeWrite()
        workFilterCalls += workFilter
        updateFailWith?.let { throw it }
        stored = stored.map { if (it.id == zone.id) zone else it }.toMutableList()
    }

    /** Runs after a delete is recorded and before it takes effect, so a test can hold it in flight. */
    public var beforeDelete: suspend () -> Unit = {}

    override suspend fun delete(id: WatchZoneId) {
        deleteCalls += id
        beforeDelete()
        deleteFailWith?.let { throw it }
        stored.removeAll { it.id == id }
    }
}
