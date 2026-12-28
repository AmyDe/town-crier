package uk.towncrierapp.domain.subscriptions

/**
 * Device-local cache of the last resolved [SubscriptionTier]: read on cold
 * start before the server answers, and the fallback when ensure-profile fails.
 */
public interface SubscriptionTierCache {
    /** The last persisted tier, or `null` if nothing has been cached yet. */
    public suspend fun read(): SubscriptionTier?

    public suspend fun write(tier: SubscriptionTier)

    public suspend fun clear()
}
