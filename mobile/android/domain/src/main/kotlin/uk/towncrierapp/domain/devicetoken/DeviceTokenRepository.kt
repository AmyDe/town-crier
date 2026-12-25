package uk.towncrierapp.domain.devicetoken

/** The server's record of which devices get the signed-in account's push alerts. */
public interface DeviceTokenRepository {
    /** Adds [token] to the account, or refreshes it. */
    public suspend fun register(token: String)

    /** Removes [token] from the account. Succeeds if it was never registered. */
    public suspend fun remove(token: String)
}
