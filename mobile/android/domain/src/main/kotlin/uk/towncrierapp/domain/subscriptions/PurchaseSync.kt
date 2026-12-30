package uk.towncrierapp.domain.subscriptions

/**
 * @property tier what the store's purchases grant this account now.
 * @property owned purchases not known to belong to someone else.
 * @property claimedByAnother the user must be told a purchase belongs to a different account.
 * @property storeRead `false` when the store could not be asked, so [owned] says nothing.
 */
public data class PurchaseSyncResult(
    val tier: SubscriptionTier = SubscriptionTier.FREE,
    val owned: List<StorePurchase> = emptyList(),
    val claimedByAnother: Boolean = false,
    val billingUnavailable: Boolean = false,
    val storeRead: Boolean = true,
)

/** Sends the store's purchases to the server. One instance belongs to one signed-in account. */
public class PurchaseSync(
    private val store: SubscriptionStore,
    private val server: SubscriptionServer,
) {
    /** Records a purchase made while this account was signed in, so it counts before the server answers. */
    public fun boughtHere(purchaseToken: String): Unit = TODO()

    /** [userAsked] is true for a purchase or a restore, which checks and reports claimed purchases again. */
    public suspend fun run(
        accountToken: String?,
        userAsked: Boolean = false,
    ): PurchaseSyncResult = TODO()
}
