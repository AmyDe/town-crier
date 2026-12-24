package uk.towncrierapp.app

import uk.towncrierapp.domain.devicetoken.DeviceTokenRepository

@Suppress("UnusedPrivateProperty")
// Nothing is built from the core until push registration exists.
internal class PushGraph(
    core: AppCore,
) {
    // No device token is registered yet, so sign-out and account deletion have none to remove.
    val deviceTokenRepository: DeviceTokenRepository? = null
}
