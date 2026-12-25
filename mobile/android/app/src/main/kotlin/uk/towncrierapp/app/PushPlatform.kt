package uk.towncrierapp.app

import uk.towncrierapp.domain.devicetoken.PushTokenSource

/** What push needs from Android. [isAvailable] is false in a build with no Firebase project. */
internal class PushPlatform(
    val tokens: PushTokenSource,
    val isAvailable: Boolean,
    val clearNotifications: () -> Unit,
)

internal object NoPushTokenSource : PushTokenSource {
    override suspend fun currentToken(): String? = null

    override suspend fun deleteToken() = Unit
}
