package uk.towncrierapp.domain.devicetoken

import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull
import uk.towncrierapp.domain.auth.DomainError

private const val REMOVAL_TIMEOUT_MILLIS = 5_000L
private const val DISCARD_TIMEOUT_MILLIS = 3_000L

/**
 * Keeps the server's registration of this device in step with the session, one request at a time.
 * [currentSession] identifies the signed-in stretch, or is `null` when signed out.
 */
public class PushRegistration(
    private val tokens: PushTokenSource,
    private val repository: DeviceTokenRepository,
    private val currentSession: () -> Any?,
) {
    private val oneAtATime = Mutex()
    private var isOwed = false
    private var leavingSession: Any? = null

    /** Registers the current token for the session. A failure is left for [retryIfFailed]. */
    public suspend fun register() {
        oneAtATime.withLock { send() }
    }

    /** For a return to the app. */
    public suspend fun retryIfFailed() {
        oneAtATime.withLock { if (isOwed) send() }
    }

    /**
     * Call while the session can still make requests. Deletes the token on the device too, so that a failed
     * request leaves no alerts arriving. Gives up after a few seconds, and throws if the server refuses.
     */
    public suspend fun removeForSignOut() {
        leavingSession = currentSession()
        try {
            withTimeoutOrNull(REMOVAL_TIMEOUT_MILLIS) {
                oneAtATime.withLock { tokens.currentToken()?.let { repository.remove(it) } }
            }
        } finally {
            deleteOnDevice()
        }
    }

    /** The session that [removeForSignOut] was for carries on, so it is registered again. */
    public suspend fun signOutFailed() {
        leavingSession = null
        register()
    }

    /** For a session that ended without a chance to tell the server. */
    public suspend fun discard() {
        oneAtATime.withLock { deleteOnDevice() }
    }

    private suspend fun deleteOnDevice() {
        withTimeoutOrNull(DISCARD_TIMEOUT_MILLIS) { tokens.deleteToken() }
    }

    @Suppress("SwallowedException") // Owed until a later attempt succeeds.
    private suspend fun send() {
        val session = currentSession() ?: return
        if (session === leavingSession) return
        isOwed = true
        val token = tokens.currentToken() ?: return
        try {
            repository.register(token)
            isOwed = false
        } catch (e: DomainError) {
            // See above.
        }
    }
}
