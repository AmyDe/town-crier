package uk.towncrierapp.domain.notifications

/** Hand-written fake for [NotificationPermission]. */
public class FakeNotificationPermission(
    public var current: NotificationPermissionStatus = NotificationPermissionStatus.GRANTED,
) : NotificationPermission {
    public val recordRequestCalls: MutableList<Unit> = mutableListOf()

    override suspend fun status(): NotificationPermissionStatus = current

    override suspend fun recordRequest() {
        recordRequestCalls += Unit
    }
}
