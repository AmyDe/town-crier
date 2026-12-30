package uk.towncrierapp.domain.subscriptions

import uk.towncrierapp.domain.profile.SubscriptionSource

/** What limits the plans a user can be sold. [purchases] are those the store holds for this account. */
public data class Buyer(
    val source: SubscriptionSource?,
    val profileKnown: Boolean,
    val tier: SubscriptionTier,
    val purchases: List<StorePurchase>,
) {
    public fun canBuy(product: SubscriptionProduct): Boolean = TODO()
}

/** The subscription that buying [target] replaces, or `null` when it replaces none. */
public fun replacementFor(
    target: SubscriptionProduct,
    purchases: List<StorePurchase>,
): Replacement? = TODO()

/** [boughtPeriod] is the Pro period bought on this device, `null` when unknown: the store does not report it. */
public fun isCurrentPlan(
    product: SubscriptionProduct,
    purchases: List<StorePurchase>,
    boughtPeriod: SubscriptionPeriod?,
): Boolean = TODO()

/** What a year of Pro saves against twelve monthly payments, or `null` when it is under 1%. */
public fun annualSavingPercent(products: List<SubscriptionProduct>): Int? = TODO()
