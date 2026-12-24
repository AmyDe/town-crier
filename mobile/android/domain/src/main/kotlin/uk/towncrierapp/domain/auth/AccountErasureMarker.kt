package uk.towncrierapp.domain.auth

/** A device latch saying that erasing an account's stored data was started and has not fully succeeded. */
public interface AccountErasureMarker {
    public suspend fun isErasurePending(): Boolean

    public suspend fun setErasurePending(pending: Boolean)
}
