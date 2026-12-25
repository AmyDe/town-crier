package uk.towncrierapp.domain.auth

public class FakeSessionKeyStore : SessionKeyStore {
    public var stored: String? = null
    public var writeFailure: Exception? = null

    override suspend fun read(): String? = stored

    override suspend fun write(key: String) {
        writeFailure?.let { throw it }
        stored = key
    }

    override suspend fun clear() {
        stored = null
    }
}
