package uk.towncrierapp.domain.subscriptions

/**
 * The richer of [serverTier] and [jwtTier]. A `null` [serverTier] (ensure-profile
 * failed) also counts [cachedTier], so a transient failure never downgrades a
 * paying user to Free.
 */
public fun resolveTier(
    serverTier: SubscriptionTier?,
    cachedTier: SubscriptionTier,
    jwtTier: SubscriptionTier,
): SubscriptionTier {
    val effectiveServerTier = serverTier ?: maxOf(cachedTier, jwtTier)
    return maxOf(effectiveServerTier, jwtTier)
}
