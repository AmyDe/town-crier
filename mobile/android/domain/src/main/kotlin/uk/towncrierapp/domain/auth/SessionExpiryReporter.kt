package uk.towncrierapp.domain.auth

/** Told by the API layer that a request ended in [DomainError.SessionExpired]. */
public interface SessionExpiryReporter {
    /** An opaque handle for the session a request starts in, or `null` when there is none. */
    public fun currentSessionToken(): Any?

    /** Ends the session behind [sessionToken]. A stale or `null` token is ignored, so repeat reports are harmless. */
    public suspend fun sessionExpired(sessionToken: Any?)

    /** Reports nowhere. */
    public object None : SessionExpiryReporter {
        override fun currentSessionToken(): Any? = null

        override suspend fun sessionExpired(sessionToken: Any?): Unit = Unit
    }
}
