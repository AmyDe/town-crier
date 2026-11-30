package uk.towncrierapp.domain.subscriptions

/**
 * Wraps a [SubscriptionTier] and delegates to [EntitlementMap], so ViewModels can
 * gate and badge controls without a network round-trip.
 */
public data class FeatureGate(
    public val tier: SubscriptionTier,
) {
    /** Returns whether the current tier grants the specified entitlement. */
    public fun hasEntitlement(entitlement: Entitlement): Boolean = EntitlementMap.hasEntitlement(entitlement, tier)

    /** Returns whether the current tier allows adding another item for the given quota. */
    public fun canAdd(
        quota: Quota,
        currentCount: Int,
    ): Boolean = EntitlementMap.canAdd(tier, currentCount, quota)

    /** True when the current tier does not grant [entitlement] — drives an "Upgrade" badge. */
    public fun shouldShowUpgradeBadge(entitlement: Entitlement): Boolean = !hasEntitlement(entitlement)

    /** True when [currentCount] has reached the tier's limit for [quota] — drives an "Upgrade" badge. */
    public fun shouldShowUpgradeBadge(
        quota: Quota,
        currentCount: Int,
    ): Boolean = !canAdd(quota, currentCount)
}
