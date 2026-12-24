package uk.towncrierapp.domain.notifications

public enum class NotificationPermissionStatus {
    /** Android can still ask, and this app has not asked from here. */
    NOT_DETERMINED,

    /** Notifications are off, and only system settings or a further request can turn them on. */
    DENIED,
    GRANTED,
}

/** Port for the system notification permission. Asking needs an Activity, so the screen does that itself. */
public interface NotificationPermission {
    public suspend fun status(): NotificationPermissionStatus

    /** Records that the system was asked, which Android cannot tell us afterwards. */
    public suspend fun recordRequest()
}
