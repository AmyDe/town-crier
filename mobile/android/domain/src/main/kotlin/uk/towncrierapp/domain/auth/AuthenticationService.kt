package uk.towncrierapp.domain.auth

/**
 * Port for authentication operations. Implementations handle Universal Login,
 * signed-in-session storage, and token refresh via Auth0. `login()`/`logout()`
 * intentionally take no Android `Context` — the `:data` implementation sources
 * the current foreground activity itself (see `CurrentActivityProvider` in
 * `:data`) so this port stays plain-Kotlin and mockable-by-fake.
 */
public interface AuthenticationService {
    /**
     * Presents Universal Login at [screen] and returns the resulting session. Throws
     * [DomainError.AuthenticationCancelled] when the user closes the browser, and
     * [DomainError.AuthenticationFailed] for any other failure.
     */
    public suspend fun login(screen: AuthScreen = AuthScreen.LogIn): AuthSession

    /**
     * Suspends until a sign-in completes that no [login] call is waiting for, because the screen that started it
     * was destroyed. Returns each such session once, and throws [DomainError.AuthenticationFailed] if it failed.
     */
    public suspend fun awaitRestoredSignIn(): AuthSession

    /**
     * Ends the remote SSO session, then clears local credentials. Throws [DomainError.LogoutFailed], keeping the
     * local session, when the remote step fails.
     */
    public suspend fun logout()

    /**
     * Signs out after the account has been deleted: local credentials are cleared first, so a
     * [DomainError.LogoutFailed] from the remote step still leaves the user signed out.
     */
    public suspend fun deleteAccount()

    /** Clears local credentials and any cached session, without a remote sign-out. */
    public suspend fun clearLocalSession()

    /** The account id held with the stored credentials, read without a network call, or `null` if none. */
    public suspend fun storedAccountId(): String?

    /**
     * Refreshes an expired (or about-to-expire) session. Throws [DomainError.SessionExpired] when the refresh
     * token is unusable, and [DomainError.NetworkUnavailable] when it could not be tried, which keeps the session.
     */
    public suspend fun refreshSession(): AuthSession

    /**
     * Returns the current session, or `null` if the user is not signed in. Renews an expired access token first,
     * and throws as [refreshSession] does when that fails.
     */
    public suspend fun currentSession(): AuthSession?
}
