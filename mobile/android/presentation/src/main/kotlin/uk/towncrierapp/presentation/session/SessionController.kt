package uk.towncrierapp.presentation.session

import androidx.lifecycle.ViewModelStore
import androidx.lifecycle.ViewModelStoreOwner
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import uk.towncrierapp.domain.auth.AuthSession
import uk.towncrierapp.domain.auth.AuthenticationService
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.SessionExpiryReporter
import uk.towncrierapp.domain.auth.SessionKeyStore
import uk.towncrierapp.presentation.sharing.PendingLinkHolder
import java.util.UUID

/**
 * The single owner of [SessionState], and the account boundary: leaving [SessionState.SignedIn] clears the
 * account's ViewModels, pending link and stored data, and the state stays [SessionState.Restoring] until that
 * data is erased. Entering it clears [signedOutViewModels].
 *
 * Call from the main thread, as ending a session clears a ViewModelStore.
 */
public class SessionController(
    private val authService: AuthenticationService,
    private val pendingLinkHolder: PendingLinkHolder,
    private val accountData: AccountData,
    private val sessionKeys: SessionKeyStore,
) : SessionExpiryReporter {
    private val transitions = Mutex()
    private val _state = MutableStateFlow<SessionState>(SessionState.Restoring)
    public val state: StateFlow<SessionState> = _state.asStateFlow()

    /** Owns the signed-out screens' ViewModels. Emptied at each sign-in, so no signed-out work outlives it. */
    public val signedOutViewModels: ViewModelStoreOwner =
        object : ViewModelStoreOwner {
            override val viewModelStore: ViewModelStore = ViewModelStore()
        }

    private var signingOutAccount: AccountScope? = null

    /** Reads the stored session on a cold start. Does nothing once the state has left [SessionState.Restoring]. */
    @Suppress("SwallowedException", "TooGenericExceptionCaught")
    // Any failure other than an expired session says nothing about whether the user is still signed in,
    // so the stored account id decides.
    public suspend fun restore() {
        transitions.withLock {
            if (_state.value != SessionState.Restoring) return
            val accountId =
                try {
                    authService.currentSession()?.userProfile?.userId
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError.SessionExpired) {
                    expire()
                    return
                } catch (e: Exception) {
                    storedAccountIdOrNull()
                }
            if (accountId == null) {
                end(SessionState.SignedOut)
            } else {
                accountData.eraseIfPending()
                // A session signed in before keys were stored saved its UI state under the account id.
                enter(AccountScope(accountId, key = sessionKeys.readOrNull() ?: accountId))
            }
        }
    }

    public suspend fun signedIn(session: AuthSession) {
        transitions.withLock {
            if (_state.value is SessionState.SignedIn) end(SessionState.SignedOut)
            // Again, in case the last erasure failed or the process died part-way through it.
            accountData.eraseIfPending()
            accountData.erase()
            val key = UUID.randomUUID().toString()
            // After the erasures, which remove the last session's key.
            sessionKeys.writeIfPossible(key)
            enter(AccountScope(session.userProfile.userId, key))
        }
    }

    /** Stops expiry reports for [account] while it signs out, when requests are expected to fail. */
    public fun signingOut(account: AccountScope) {
        signingOutAccount = account
    }

    public fun signOutFailed(account: AccountScope) {
        if (signingOutAccount === account) signingOutAccount = null
    }

    /** Ends [account]'s session once its credentials are gone. Ignored if another session has since started. */
    public suspend fun signedOut(account: AccountScope) {
        withContext(NonCancellable) {
            transitions.withLock {
                if (currentAccount === account) end(SessionState.SignedOut)
            }
        }
    }

    override fun currentSessionToken(): Any? = currentAccount

    override suspend fun sessionExpired(sessionToken: Any?) {
        if (sessionToken == null) return
        withContext(NonCancellable) {
            transitions.withLock {
                if (currentAccount === sessionToken && signingOutAccount !== sessionToken) expire()
            }
        }
    }

    /** Drops the screens' ViewModels without ending a session, for when no Activity is left. */
    public fun releaseViewModels() {
        signedOutViewModels.viewModelStore.clear()
        currentAccount?.viewModelStore?.clear()
    }

    @Suppress("SwallowedException", "TooGenericExceptionCaught")
    // A throw here would leave the state Restoring for good.
    private val storedAccountIdOrNull: suspend () -> String? = {
        try {
            authService.storedAccountId()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            null
        }
    }

    private val enter: (AccountScope) -> Unit = { account ->
        pendingLinkHolder.onAuthenticationChanged(authenticated = true)
        _state.value = SessionState.SignedIn(account)
        signedOutViewModels.viewModelStore.clear()
    }

    private val currentAccount: AccountScope?
        get() = (_state.value as? SessionState.SignedIn)?.account

    private suspend fun expire() {
        withContext(NonCancellable) {
            authService.clearLocalSession()
            end(SessionState.Expired)
        }
    }

    // Often reached from a ViewModel that clearing the store cancels, hence NonCancellable.
    private suspend fun end(next: SessionState) {
        withContext(NonCancellable) {
            val ended = currentAccount
            // Signed-out screens must not read what the ended account stored.
            _state.value = if (ended == null) next else SessionState.Restoring
            ended?.viewModelStore?.clear()
            signingOutAccount = null
            pendingLinkHolder.onAuthenticationChanged(authenticated = false)
            if (ended != null) {
                try {
                    accountData.eraseAtSessionEnd()
                } finally {
                    _state.value = next
                }
            } else {
                // No session ran, so what a signed-out user stored stays.
                accountData.eraseIfPending()
                accountData.erase()
            }
        }
    }
}

@Suppress("SwallowedException", "TooGenericExceptionCaught")
// The cost of a lost key is the open screen after process death, which must not fail a sign-in.
private suspend fun SessionKeyStore.writeIfPossible(key: String): Boolean =
    try {
        write(key)
        true
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        false
    }

@Suppress("SwallowedException", "TooGenericExceptionCaught")
private suspend fun SessionKeyStore.readOrNull(): String? =
    try {
        read()
    } catch (e: CancellationException) {
        throw e
    } catch (e: Exception) {
        null
    }
