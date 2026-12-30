package uk.towncrierapp.presentation.features.paywall

import uk.towncrierapp.domain.auth.AuthenticationService
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.BoughtPlanStore
import uk.towncrierapp.domain.subscriptions.PurchaseSync
import uk.towncrierapp.domain.subscriptions.PurchaseSyncResult
import uk.towncrierapp.domain.subscriptions.StorePurchase
import uk.towncrierapp.domain.subscriptions.SubscriptionPeriod
import uk.towncrierapp.domain.subscriptions.SubscriptionProduct
import uk.towncrierapp.domain.subscriptions.SubscriptionStore
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.subscriptions.replacementFor

/** How a purchase ended when the store did not throw. */
internal sealed interface PurchaseOutcome {
    data object Pending : PurchaseOutcome

    /** The new plan starts when the paid period ends. */
    data object Scheduled : PurchaseOutcome

    data class Recorded(
        val result: PurchaseSyncResult,
        val leftARenewingSubscription: Boolean,
    ) : PurchaseOutcome
}

/** Buys and restores, then tells the rest of the app. */
public class PurchaseFlow(
    private val store: SubscriptionStore,
    private val sync: PurchaseSync,
    private val boughtPlans: BoughtPlanStore,
    private val authentication: AuthenticationService,
    private val onPurchasesChanged: suspend () -> Unit,
) {
    /** @throws DomainError when the store does not complete the purchase. */
    internal suspend fun buy(
        product: SubscriptionProduct,
        accountToken: String?,
        owned: List<StorePurchase>,
    ): PurchaseOutcome {
        val bought =
            store.purchase(product, accountToken, replacementFor(product, owned))
                ?: return PurchaseOutcome.Scheduled
        if (bought.isPending) return PurchaseOutcome.Pending
        sync.boughtHere(bought.purchaseToken)
        if (product.tier == SubscriptionTier.PRO && product.period != SubscriptionPeriod.LIFETIME) {
            boughtPlans.write(product.period)
        }
        val result = sync.run(accountToken, userAsked = true)
        announce()
        val renewing = owned.any { !it.isLifetime && it.isUsable && it.isAutoRenewing }
        return PurchaseOutcome.Recorded(result, product.period == SubscriptionPeriod.LIFETIME && renewing)
    }

    internal suspend fun restore(accountToken: String?): PurchaseSyncResult {
        val result = sync.run(accountToken, userAsked = true)
        if (result.owned.any { it.isUsable }) announce()
        return result
    }

    @Suppress("SwallowedException")
    // The refreshed token only carries the tier sooner; the server stays authoritative without it.
    private suspend fun announce() {
        try {
            authentication.refreshSession()
        } catch (e: DomainError) {
            // See above.
        }
        onPurchasesChanged()
    }
}
