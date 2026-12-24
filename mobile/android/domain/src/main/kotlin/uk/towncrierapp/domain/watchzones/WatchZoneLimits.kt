package uk.towncrierapp.domain.watchzones

import uk.towncrierapp.domain.subscriptions.EntitlementMap
import uk.towncrierapp.domain.subscriptions.Quota
import uk.towncrierapp.domain.subscriptions.SubscriptionTier

/**
 * Per-tier watch-zone limits. Zone count delegates to [EntitlementMap]; the
 * radius cap is client-enforced only. The server ceiling is a flat 10 km for
 * every tier, so bump the server first before ever raising these.
 */
public data class WatchZoneLimits(
    public val tier: SubscriptionTier,
) {
    public val maxZones: Int = EntitlementMap.limit(tier, Quota.WATCH_ZONES)

    public val maxRadiusMetres: Double =
        when (tier) {
            SubscriptionTier.FREE -> 2_000.0
            SubscriptionTier.PERSONAL -> 5_000.0
            SubscriptionTier.PRO -> 10_000.0
        }

    /**
     * Whether this tier can draw a custom-shape (polygon) zone rather than
     * only a circle. Mirrors the server's
     * `SubscriptionTier.AllowsCustomBoundary()` (`t.IsPaid()`) and iOS
     * `WatchZoneLimits.allowsCustomBoundary`.
     */
    public val allowsCustomBoundary: Boolean = tier != SubscriptionTier.FREE

    /** Whether the user can add another zone given their current count. */
    public fun canAddZone(currentCount: Int): Boolean = currentCount < maxZones

    /** Clamps a radius to the tier's maximum. */
    public fun clampRadius(radiusMetres: Double): Double = minOf(radiusMetres, maxRadiusMetres)
}
