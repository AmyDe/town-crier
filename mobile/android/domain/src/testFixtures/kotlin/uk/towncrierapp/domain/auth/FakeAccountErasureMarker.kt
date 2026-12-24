package uk.towncrierapp.domain.auth

public class FakeAccountErasureMarker(
    public var pending: Boolean = false,
) : AccountErasureMarker {
    public var failure: Exception? = null

    override suspend fun isErasurePending(): Boolean {
        failure?.let { throw it }
        return pending
    }

    override suspend fun setErasurePending(pending: Boolean) {
        failure?.let { throw it }
        this.pending = pending
    }
}
