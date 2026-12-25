package uk.towncrierapp.app

import kotlinx.coroutines.flow.Flow
import uk.towncrierapp.data.devicetoken.ApiDeviceTokenRepository
import uk.towncrierapp.domain.devicetoken.PushRegistration
import uk.towncrierapp.presentation.session.SessionState

internal class PushGraph(
    core: AppCore,
    currentSession: () -> Any?,
) {
    val isAvailable: Boolean = core.platform.push.isAvailable

    val registration =
        PushRegistration(core.platform.push.tokens, ApiDeviceTokenRepository(core.apiClient), currentSession)

    init {
        // The alerts in the shade belong to the account that is leaving.
        core.storage.accountData.register { core.platform.push.clearNotifications() }
    }

    /** Registers each session as it starts, and drops the token of one that expired. Never returns for a StateFlow. */
    suspend fun follow(sessions: Flow<SessionState>) {
        sessions.collect { state ->
            when (state) {
                is SessionState.SignedIn -> registration.register()
                SessionState.Expired -> registration.discard()
                SessionState.Restoring, SessionState.SignedOut -> Unit
            }
        }
    }
}
