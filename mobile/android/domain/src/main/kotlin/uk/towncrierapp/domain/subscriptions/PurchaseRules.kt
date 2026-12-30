package uk.towncrierapp.domain.subscriptions

import uk.towncrierapp.domain.profile.SubscriptionSource
import kotlin.math.roundToInt

private const val MONTHS_PER_YEAR = 12
private const val PERCENT = 100.0

/** What limits the plans a user can be sold. [purchases] are those the store holds for this account. */
public data class Buyer(
    val source: SubscriptionSource?,
    val profileKnown: Boolean,
    val tier: SubscriptionTier,
    val purchases: List<StorePurchase>,
) {
    public fun canBuy(product: SubscriptionProduct): Boolean =
        when {
            purchases.any { it.isLifetime && it.isUsable } -> false
            purchases.any { it.isPending && it.productId == product.productId } -> false
            !profileKnown -> tier == SubscriptionTier.FREE || purchases.isNotEmpty()
            else -> sourceAllows(product)
        }

    private fun sourceAllows(product: SubscriptionProduct): Boolean =
        when (source) {
            null, SubscriptionSource.OFFER_CODE, SubscriptionSource.ADMIN -> {
                true
            }

            SubscriptionSource.STRIPE -> {
                product.period == SubscriptionPeriod.LIFETIME
            }

            // With no local purchase the plan sits on another Google account, so a second one would double charge.
            SubscriptionSource.GOOGLE -> {
                product.period == SubscriptionPeriod.LIFETIME ||
                    purchases.subscription() != null
            }

            SubscriptionSource.APPLE, SubscriptionSource.ELSEWHERE,
            SubscriptionSource.APPLE_LIFETIME, SubscriptionSource.STRIPE_LIFETIME, SubscriptionSource.GOOGLE_LIFETIME,
            -> {
                false
            }
        }
}

private fun List<StorePurchase>.subscription(): StorePurchase? = firstOrNull { !it.isLifetime && it.isUsable }

/** The subscription that buying [target] replaces, or `null` when it replaces none. */
public fun replacementFor(
    target: SubscriptionProduct,
    purchases: List<StorePurchase>,
): Replacement? {
    if (target.period == SubscriptionPeriod.LIFETIME) return null
    val old = purchases.subscription() ?: return null
    val mode =
        when {
            old.productId == PlayProductIds.PERSONAL -> ReplacementMode.CHARGE_PRORATED_PRICE
            target.tier == SubscriptionTier.PERSONAL -> ReplacementMode.DEFERRED
            target.period == SubscriptionPeriod.ANNUAL -> ReplacementMode.CHARGE_FULL_PRICE
            else -> ReplacementMode.WITHOUT_PRORATION
        }
    return Replacement(old.productId, old.purchaseToken, mode)
}

/** [boughtPeriod] is the Pro period bought on this device, `null` when unknown: the store does not report it. */
public fun isCurrentPlan(
    product: SubscriptionProduct,
    purchases: List<StorePurchase>,
    boughtPeriod: SubscriptionPeriod?,
): Boolean {
    val held = purchases.any { it.productId == product.productId && it.isUsable }
    return held && (product.productId != PlayProductIds.PRO || boughtPeriod == null || boughtPeriod == product.period)
}

/** What a year of Pro saves against twelve monthly payments, or `null` when it is under 1%. */
public fun annualSavingPercent(products: List<SubscriptionProduct>): Int? {
    val pro = products.filter { it.tier == SubscriptionTier.PRO }
    val monthly = pro.firstOrNull { it.period == SubscriptionPeriod.MONTHLY } ?: return null
    val annual = pro.firstOrNull { it.period == SubscriptionPeriod.ANNUAL } ?: return null
    val yearOfMonthly = monthly.priceMicros * MONTHS_PER_YEAR
    if (yearOfMonthly <= 0) return null
    return ((yearOfMonthly - annual.priceMicros) * PERCENT / yearOfMonthly.toDouble()).roundToInt().takeIf { it >= 1 }
}
