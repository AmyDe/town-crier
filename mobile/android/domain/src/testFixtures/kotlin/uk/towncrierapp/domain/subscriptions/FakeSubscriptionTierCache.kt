package uk.towncrierapp.domain.subscriptions

public class FakeSubscriptionTierCache(
    public var stored: SubscriptionTier? = null,
) : SubscriptionTierCache {
    public var clearFailure: Exception? = null
    public val writeCalls: MutableList<SubscriptionTier> = mutableListOf()

    override suspend fun read(): SubscriptionTier? = stored

    override suspend fun write(tier: SubscriptionTier) {
        writeCalls += tier
        stored = tier
    }

    override suspend fun clear() {
        clearFailure?.let { throw it }
        stored = null
    }
}
