package uk.towncrierapp.domain.subscriptions

/** How often a plan is paid for. Declaration order is the order plans are offered in. */
public enum class SubscriptionPeriod { MONTHLY, ANNUAL, LIFETIME }

/** The Google Play product ids the server accepts. */
public object PlayProductIds {
    public const val PERSONAL: String = "uk.towncrierapp.personal"
    public const val PRO: String = "uk.towncrierapp.pro"
    public const val LIFETIME: String = "uk.towncrierapp.pro.lifetime"

    /** The tier [productId] pays for, or `null` for a product this build does not sell. */
    public fun tierOf(productId: String): SubscriptionTier? =
        when (productId) {
            PERSONAL -> SubscriptionTier.PERSONAL
            PRO, LIFETIME -> SubscriptionTier.PRO
            else -> null
        }
}

/**
 * A plan the store offers this user. [basePlanId] is `null` for a one-time product, and [trialDays]
 * is set only when the store says this user is eligible for a free trial.
 */
public data class SubscriptionProduct(
    val productId: String,
    val basePlanId: String?,
    val tier: SubscriptionTier,
    val period: SubscriptionPeriod,
    val displayPrice: String,
    val priceMicros: Long,
    val currencyCode: String,
    val trialDays: Int? = null,
)
