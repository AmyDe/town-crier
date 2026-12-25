package uk.towncrierapp.domain.devicetoken

/** This install's push token. Neither call throws: a build or a device without push has no token. */
public interface PushTokenSource {
    /** The current token, making one if there is none, or `null` if push is not available now. */
    public suspend fun currentToken(): String?

    /** Stops the current token from receiving anything. */
    public suspend fun deleteToken()
}
