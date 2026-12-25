package uk.towncrierapp.domain.devicetoken

/** Hand-written fake for [PushTokenSource]. */
public class FakePushTokenSource(
    public var token: String? = "token-1",
) : PushTokenSource {
    public val currentTokenCalls: MutableList<Unit> = mutableListOf()
    public val deleteTokenCalls: MutableList<Unit> = mutableListOf()

    override suspend fun currentToken(): String? {
        currentTokenCalls += Unit
        return token
    }

    override suspend fun deleteToken() {
        deleteTokenCalls += Unit
    }
}
