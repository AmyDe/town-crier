package uk.towncrierapp.domain.auth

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
    public val loginCalls: MutableList<Unit> = mutableListOf()
    public val logoutCalls: MutableList<Unit> = mutableListOf()
    public val refreshSessionCalls: MutableList<Unit> = mutableListOf()

    override suspend fun login(): AuthSession {
        loginCalls += Unit
        return loginResult.getOrThrow()
    }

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
