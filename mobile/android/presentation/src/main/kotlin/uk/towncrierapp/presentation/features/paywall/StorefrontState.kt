package uk.towncrierapp.presentation.features.paywall

import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.Buyer
import uk.towncrierapp.domain.subscriptions.PlayProductIds
import uk.towncrierapp.domain.subscriptions.PurchaseSyncResult
import uk.towncrierapp.domain.subscriptions.SubscriptionPeriod
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.subscriptions.annualSavingPercent
import uk.towncrierapp.domain.subscriptions.isCurrentPlan
import uk.towncrierapp.presentation.subscriptions.paymentNotice

internal fun Storefront.adopting(result: PurchaseSyncResult): Storefront {
    if (!result.storeRead) return this
    return copy(
        purchases = result,
        isSellingEnabled =
            isSellingEnabled && !result.unconfirmed && result.failure != DomainError.BillingUnavailable,
    )
}

internal fun Storefront.initialPeriod(boughtPeriod: SubscriptionPeriod?): SubscriptionPeriod {
    val owned = purchases.owned
    val ownsLifetime =
        owned.any { it.isLifetime && it.isUsable } || profile?.subscriptionSource?.isLifetime == true
    val ownsPro = owned.any { it.productId == PlayProductIds.PRO && it.isUsable }
    return when {
        ownsLifetime -> SubscriptionPeriod.LIFETIME
        ownsPro -> boughtPeriod ?: SubscriptionPeriod.ANNUAL
        else -> SubscriptionPeriod.ANNUAL
    }
}

/** The plan cards and notices for what [store] holds. */
internal fun PaywallUiState.showing(
    store: Storefront,
    tier: SubscriptionTier,
    boughtPeriod: SubscriptionPeriod?,
): PaywallUiState {
    val owned = store.purchases.owned
    val source = store.profile?.subscriptionSource
    val held = owned.firstOrNull { !it.isLifetime && it.isUsable }
    val buyer = Buyer(source, store.profile != null, tier, owned)
    val cards =
        store.products.map { product ->
            val heldElsewhere = source?.isLifetime == true && product.tier == SubscriptionTier.PRO
            PlanCard(
                product,
                canBuy = store.isSellingEnabled && buyer.canBuy(product),
                isCurrent = heldElsewhere || isCurrentPlan(product, owned, boughtPeriod),
            )
        }
    return copy(
        plans = cards,
        savingPercent = annualSavingPercent(store.products),
        notice = paymentNotice(source, playHoldsSubscription = held != null),
        heldSubscriptionProductId = held?.productId,
        isSellingUnavailable = !store.isSellingEnabled,
        isPurchasePending = isPurchasePending || owned.any { it.isPending },
    )
}
