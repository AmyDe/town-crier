package uk.towncrierapp.domain.subscriptions

/**
 * A purchase the store holds for the device's store account. [accountId] is the obfuscated account
 * id attached when it was bought, or `null` when none was.
 */
public data class StorePurchase(
    val productId: String,
    val purchaseToken: String,
    val accountId: String? = null,
    val isPending: Boolean = false,
    val isSuspended: Boolean = false,
    val isAcknowledged: Boolean = false,
    val isAutoRenewing: Boolean = true,
) {
    /** Paid for and not suspended: the only state that can grant anything. */
    val isUsable: Boolean get() = !isPending && !isSuspended

    val isLifetime: Boolean get() = productId == PlayProductIds.LIFETIME

    override fun toString(): String = "StorePurchase(productId=$productId)"
}
