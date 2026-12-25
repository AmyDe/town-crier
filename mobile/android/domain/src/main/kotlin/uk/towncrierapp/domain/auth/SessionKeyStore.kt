package uk.towncrierapp.domain.auth

/**
 * The key that the current sign-in saves its UI state under, kept so that a restored session finds that state
 * again. It is random: it names no account and holds no credential.
 */
public interface SessionKeyStore {
    public suspend fun read(): String?

    public suspend fun write(key: String)

    public suspend fun clear()
}
