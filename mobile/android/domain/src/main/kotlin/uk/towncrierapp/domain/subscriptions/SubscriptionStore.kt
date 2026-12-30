package uk.towncrierapp.domain.subscriptions

import kotlinx.coroutines.flow.Flow

/** When a replacement of one subscription by another takes effect and what it costs. */
public enum class ReplacementMode { CHARGE_PRORATED_PRICE, CHARGE_FULL_PRICE, WITHOUT_PRORATION, DEFERRED }

/** The subscription a new one replaces. */
public data class Replacement(
    val oldProductId: String,
    val oldPurchaseToken: String,
    val mode: ReplacementMode,
) {
    override fun toString(): String = "Replacement(oldProductId=$oldProductId, mode=$mode)"
}

/** The device's app store. Implementations never acknowledge or consume a purchase. */
public interface SubscriptionStore {
    /** Signals that the store's purchases changed outside a [purchase] call. */
    public val updates: Flow<Unit>

    /** The plans on sale to this user, empty when the store has none. */
    public suspend fun products(): List<SubscriptionProduct>

    /** Every subscription and one-time purchase held, pending and suspended ones included. */
    public suspend fun purchases(): List<StorePurchase>

    /**
     * Runs the store's purchase screen. Returns the new purchase, which can be pending, or `null`
     * when the change waits for the end of the paid period.
     * @throws uk.towncrierapp.domain.auth.DomainError `PurchaseCancelled`, `ProductNotFound` or `PurchaseFailed`.
     */
    public suspend fun purchase(
        product: SubscriptionProduct,
        accountToken: String?,
        replacing: Replacement? = null,
    ): StorePurchase?
}
