package uk.towncrierapp.domain.subscriptions

/** The entitlement and quota checks for one [tier]. */
public data class FeatureGate(
    public val tier: SubscriptionTier,
) {
    public fun hasEntitlement(entitlement: Entitlement): Boolean = EntitlementMap.hasEntitlement(entitlement, tier)

    public fun canAdd(
        quota: Quota,
        currentCount: Int,
    ): Boolean = EntitlementMap.canAdd(tier, currentCount, quota)

    public fun shouldShowUpgradeBadge(entitlement: Entitlement): Boolean = !hasEntitlement(entitlement)

    public fun shouldShowUpgradeBadge(
        quota: Quota,
        currentCount: Int,
    ): Boolean = !canAdd(quota, currentCount)
}
