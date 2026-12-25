package uk.towncrierapp.domain.auth

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.channels.Channel

/**
 * Hand-written fake for [AuthenticationService], shared (via `:domain`'s
 * `testFixtures` source set) by `:data`'s `ApiClient` tests and
 * `:presentation`'s auth-coordinator/ViewModel tests.
 */
public class FakeAuthenticationService(
    public var currentSessionResult: AuthSession? = anAuthSession(),
) : AuthenticationService {
    public var loginResult: Result<AuthSession> = Result.success(anAuthSession())
    public var refreshSessionResult: Result<AuthSession> = Result.success(anAuthSession())

    public var currentSessionFailure: Throwable? = null
    public var logoutResult: Result<Unit> = Result.success(Unit)
    public var deleteAccountResult: Result<Unit> = Result.success(Unit)
    public var storedAccountIdResult: String? = null
    public var storedAccountIdFailure: Exception? = null

    public val deleteAccountCalls: MutableList<Unit> = mutableListOf()
    public val clearLocalSessionCalls: MutableList<Unit> = mutableListOf()
    public val loginCalls: MutableList<AuthScreen> = mutableListOf()

    /** When set, [login] waits for it, so that a test can act while the browser is open. */
    public var loginGate: CompletableDeferred<Unit>? = null

    /** What [awaitRestoredSignIn] returns, one entry each time. */
    public val restoredSignIns: Channel<Result<AuthSession>> = Channel(Channel.UNLIMITED)
    public val logoutCalls: MutableList<Unit> = mutableListOf()
    public val refreshSessionCalls: MutableList<Unit> = mutableListOf()

    override suspend fun login(screen: AuthScreen): AuthSession {
        loginCalls += screen
        loginGate?.await()
        return loginResult.getOrThrow()
    }

    override suspend fun awaitRestoredSignIn(): AuthSession = restoredSignIns.receive().getOrThrow()

    override suspend fun logout() {
        logoutCalls += Unit
        logoutResult.getOrThrow()
    }

    override suspend fun deleteAccount() {
        deleteAccountCalls += Unit
        deleteAccountResult.getOrThrow()
    }

    override suspend fun clearLocalSession() {
        clearLocalSessionCalls += Unit
    }

    override suspend fun storedAccountId(): String? {
        storedAccountIdFailure?.let { throw it }
        return storedAccountIdResult
    }

    override suspend fun refreshSession(): AuthSession {
        refreshSessionCalls += Unit
        return refreshSessionResult.getOrThrow()
    }

    override suspend fun currentSession(): AuthSession? {
        currentSessionFailure?.let { throw it }
        return currentSessionResult
    }
}
