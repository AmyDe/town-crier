package uk.towncrierapp.domain.applications

public interface NotificationStateRepository {
    public suspend fun state(): NotificationState

    /** Marks [ids] read. Capped at 500 ids per underlying request by the `:data` implementation. */
    public suspend fun markRead(ids: List<PlanningApplicationId>)

    public suspend fun markAllRead()
}
