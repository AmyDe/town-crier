package uk.towncrierapp.domain.applications

import uk.towncrierapp.domain.auth.DomainError

public class FakeSavedApplicationRepository(
    public var stored: MutableList<SavedApplication> = mutableListOf(),
) : SavedApplicationRepository {
    public var savedApplicationsFailWith: DomainError? = null
    public var saveFailWith: DomainError? = null
    public var unsaveFailWith: DomainError? = null

    public var savedApplicationsCallCount: Int = 0
    public val saveCalls: MutableList<PlanningApplicationId> = mutableListOf()
    public val unsaveCalls: MutableList<PlanningApplicationId> = mutableListOf()

    /** Runs after a call is counted and before [stored] is read, so a test can hold a call in flight. */
    public var beforeSavedApplications: suspend () -> Unit = {}

    /** Runs after a save is recorded and before it succeeds or fails, so a test can hold it in flight. */
    public var beforeSave: suspend () -> Unit = {}

    override suspend fun savedApplications(): List<SavedApplication> {
        savedApplicationsCallCount++
        beforeSavedApplications()
        savedApplicationsFailWith?.let { throw it }
        return stored.toList()
    }

    override suspend fun save(id: PlanningApplicationId) {
        saveCalls += id
        beforeSave()
        saveFailWith?.let { throw it }
    }

    override suspend fun unsave(id: PlanningApplicationId) {
        unsaveCalls += id
        unsaveFailWith?.let { throw it }
        stored.removeAll { it.applicationUid == id }
    }
}
