package uk.towncrierapp.domain.applications

public interface SavedApplicationRepository {
    /** Every saved row, in wire order, not sorted for display. */
    public suspend fun savedApplications(): List<SavedApplication>

    public suspend fun save(id: PlanningApplicationId)

    public suspend fun unsave(id: PlanningApplicationId)
}
