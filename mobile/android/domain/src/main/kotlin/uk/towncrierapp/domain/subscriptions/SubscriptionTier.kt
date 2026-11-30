package uk.towncrierapp.domain.subscriptions

/**
 * Subscription level determining feature access. Declaration order is
 * significant: enum ordinal gives `Comparable` for free, so `maxOf(a, b)`
 * always picks the richer tier when merging multiple sources (server
 * profile, cached value, JWT claim — see [resolveTier]).
 */
public enum class SubscriptionTier(
    public val wireValue: String,
) {
    FREE("Free"),
    PERSONAL("Personal"),
    PRO("Pro"),
    ;

    public companion object {
        /**
         * Parses a tier from its wire string, case-insensitively, so it accepts
         * both the server's "Personal" and the JWT `subscription_tier` claim's
         * "personal". Returns `null` for anything unrecognised.
         */
        public fun fromWireValue(value: String): SubscriptionTier? =
            entries.firstOrNull { it.wireValue.equals(value, ignoreCase = true) }
    }
}
