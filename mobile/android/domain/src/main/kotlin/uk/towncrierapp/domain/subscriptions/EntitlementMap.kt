package uk.towncrierapp.domain.subscriptions

/**
 * Maps subscription tiers to their granted entitlements and quota limits.
 * Must remain in sync with the API's entitlement map.
 */
public object EntitlementMap {
    private val paidEntitlements: Set<Entitlement> =
        setOf(Entitlement.STATUS_CHANGE_ALERTS, Entitlement.DECISION_UPDATE_ALERTS, Entitlement.HOURLY_DIGEST_EMAILS)

    public fun entitlements(tier: SubscriptionTier): Set<Entitlement> =
        when (tier) {
            SubscriptionTier.FREE -> emptySet()
            SubscriptionTier.PERSONAL, SubscriptionTier.PRO -> paidEntitlements
        }

    /** [Int.MAX_VALUE] means unlimited. */
    public fun limit(
        tier: SubscriptionTier,
        quota: Quota,
    ): Int =
        when (quota) {
            Quota.WATCH_ZONES -> {
                when (tier) {
                    SubscriptionTier.FREE -> 1
                    SubscriptionTier.PERSONAL -> 3
                    SubscriptionTier.PRO -> Int.MAX_VALUE
                }
            }
        }

    public fun hasEntitlement(
        entitlement: Entitlement,
        tier: SubscriptionTier,
    ): Boolean = entitlements(tier).contains(entitlement)

    public fun canAdd(
        tier: SubscriptionTier,
        currentCount: Int,
        quota: Quota,
    ): Boolean = currentCount < limit(tier, quota)
}
