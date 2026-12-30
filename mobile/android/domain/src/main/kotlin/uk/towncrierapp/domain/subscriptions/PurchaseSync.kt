package uk.towncrierapp.domain.subscriptions

import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withTimeoutOrNull
import uk.towncrierapp.domain.auth.DomainError
import kotlin.time.Duration.Companion.seconds

// Sign-in waits for this read, and Play can spend half a minute failing to connect.
private val STORE_READ_TIMEOUT = 5.seconds

/**
 * @property tier what the store's purchases grant this account now.
 * @property owned purchases not known to belong to someone else.
 * @property claimedByAnother the user must be told a purchase belongs to a different account.
 * @property unconfirmed a purchase was left out of [owned] because nothing says whose it is.
 * @property failure why the server could not be told about a purchase, or `null`.
 * @property storeRead `false` when the store could not be asked, so [owned] says nothing.
 */
public data class PurchaseSyncResult(
    val tier: SubscriptionTier = SubscriptionTier.FREE,
    val owned: List<StorePurchase> = emptyList(),
    val claimedByAnother: Boolean = false,
    val failure: DomainError? = null,
    val storeRead: Boolean = true,
    val unconfirmed: Boolean = false,
)

/** Sends the store's purchases to the server. One instance belongs to one signed-in account. */
public class PurchaseSync(
    private val store: SubscriptionStore,
    private val server: SubscriptionServer,
) {
    private val mutex = Mutex()
    private val boughtHere = mutableSetOf<String>()
    private val claimed = mutableSetOf<String>()

    /** Records a purchase made while this account was signed in, so it counts before the server answers. */
    public fun boughtHere(purchaseToken: String) {
        boughtHere += purchaseToken
    }

    /** The store's purchases, less those the server says are another account's. Empty when the store cannot be read. */
    public suspend fun owned(): List<StorePurchase> {
        val held = readStore().orEmpty()
        return mutex.withLock { held.filterNot { it.purchaseToken in claimed } }
    }

    /** [userAsked] is true for a purchase or a restore, which checks and reports claimed purchases again. */
    public suspend fun run(
        accountToken: String?,
        userAsked: Boolean = false,
    ): PurchaseSyncResult =
        mutex.withLock {
            val held = readStore() ?: return PurchaseSyncResult(storeRead = false)
            val checks =
                held
                    .filter { it.isUsable && PlayProductIds.tierOf(it.productId) != null }
                    .filter { userAsked || it.purchaseToken !in claimed }
                    .map { check(it, accountToken, userAsked) }
            PurchaseSyncResult(
                tier = checks.mapNotNull { it.grant }.maxOrNull() ?: SubscriptionTier.FREE,
                owned = held.filterNot { it.purchaseToken in claimed },
                claimedByAnother = checks.any { it.report },
                failure = checks.firstNotNullOfOrNull { it.failure },
            )
        }

    private class Check(
        val grant: SubscriptionTier? = null,
        val report: Boolean = false,
        val failure: DomainError? = null,
    )

    @Suppress("SwallowedException")
    private suspend fun readStore(): List<StorePurchase>? =
        withTimeoutOrNull(STORE_READ_TIMEOUT) {
            try {
                store.purchases()
            } catch (e: DomainError) {
                null
            }
        }

    private suspend fun check(
        purchase: StorePurchase,
        accountToken: String?,
        userAsked: Boolean,
    ): Check {
        val tier = PlayProductIds.tierOf(purchase.productId)
        return try {
            when (server.verify(purchase.productId, purchase.purchaseToken)) {
                PurchaseVerdict.ACTIVE -> {
                    claimed -= purchase.purchaseToken
                    Check(grant = tier)
                }

                PurchaseVerdict.CLAIMED -> {
                    val first = claimed.add(purchase.purchaseToken)
                    Check(report = userAsked || (first && !purchase.isAcknowledged))
                }

                PurchaseVerdict.PENDING, PurchaseVerdict.INACTIVE -> {
                    Check()
                }
            }
        } catch (e: DomainError) {
            val ours =
                purchase.purchaseToken in boughtHere ||
                    (purchase.accountId != null && purchase.accountId == accountToken)
            Check(grant = tier.takeIf { ours }, failure = e)
        }
    }
}
