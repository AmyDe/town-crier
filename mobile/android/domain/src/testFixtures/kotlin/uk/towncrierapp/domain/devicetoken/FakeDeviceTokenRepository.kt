package uk.towncrierapp.domain.devicetoken

/** Hand-written fake for [DeviceTokenRepository]. */
public class FakeDeviceTokenRepository(
    public var registerResult: Result<Unit> = Result.success(Unit),
    public var removeResult: Result<Unit> = Result.success(Unit),
) : DeviceTokenRepository {
    public val registerCalls: MutableList<String> = mutableListOf()
    public val removeCalls: MutableList<String> = mutableListOf()

    /** Runs inside [register] and [remove], to hold a request open. */
    public var beforeAnswer: suspend () -> Unit = {}

    override suspend fun register(token: String) {
        registerCalls += token
        beforeAnswer()
        registerResult.getOrThrow()
    }

    override suspend fun remove(token: String) {
        removeCalls += token
        beforeAnswer()
        removeResult.getOrThrow()
    }
}
