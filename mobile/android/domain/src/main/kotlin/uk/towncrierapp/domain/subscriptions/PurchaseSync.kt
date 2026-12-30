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
 * @property owned purchases the server has answered for, or that are this account's own, less claimed ones.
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
    private val answered = mutableSetOf<String>()
    private var accountToken: String? = null

    /** Records a purchase made while this account was signed in, so it counts before the server answers. */
    public fun boughtHere(purchaseToken: String) {
        boughtHere += purchaseToken
    }

    /** This account's purchases by the rule of [PurchaseSyncResult.owned]. Empty when the store cannot be read. */
    public suspend fun owned(): List<StorePurchase> {
        val held = readStore().orEmpty()
        return mutex.withLock { held.filter(::belongs) }
    }

    /** [userAsked] is true for a purchase or a restore, which checks and reports claimed purchases again. */
    public suspend fun run(
        accountToken: String?,
        userAsked: Boolean = false,
    ): PurchaseSyncResult =
        mutex.withLock {
            // A failed profile read must not forget whose purchases these are.
            accountToken?.let { this.accountToken = it }
            val held = readStore() ?: return PurchaseSyncResult(storeRead = false)
            val checks =
                held
                    .filter { it.isUsable && PlayProductIds.tierOf(it.productId) != null }
                    .filter { userAsked || it.purchaseToken !in claimed }
                    .map { check(it, userAsked) }
            PurchaseSyncResult(
                tier = checks.mapNotNull { it.grant }.maxOrNull() ?: SubscriptionTier.FREE,
                owned = held.filter(::belongs),
                unconfirmed = held.any(::isOfUnknownOwner),
                claimedByAnother = checks.any { it.report },
                failure = checks.firstNotNullOfOrNull { it.failure },
            )
        }

    private fun isOurs(purchase: StorePurchase): Boolean =
        purchase.purchaseToken in boughtHere ||
            (purchase.accountId != null && purchase.accountId == accountToken)

    private fun belongs(purchase: StorePurchase): Boolean =
        purchase.purchaseToken !in claimed && (purchase.purchaseToken in answered || isOurs(purchase))

    private fun isOfUnknownOwner(purchase: StorePurchase): Boolean =
        PlayProductIds.tierOf(purchase.productId) != null &&
            purchase.purchaseToken !in claimed &&
            !belongs(purchase)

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
        userAsked: Boolean,
    ): Check {
        val tier = PlayProductIds.tierOf(purchase.productId)
        return try {
            when (server.verify(purchase.productId, purchase.purchaseToken)) {
                PurchaseVerdict.ACTIVE -> {
                    claimed -= purchase.purchaseToken
                    answered += purchase.purchaseToken
                    Check(grant = tier)
                }

                PurchaseVerdict.CLAIMED -> {
                    val first = claimed.add(purchase.purchaseToken)
                    Check(report = userAsked || (first && !purchase.isAcknowledged))
                }

                PurchaseVerdict.PENDING, PurchaseVerdict.INACTIVE -> {
                    answered += purchase.purchaseToken
                    Check()
                }
            }
        } catch (e: DomainError) {
            Check(grant = tier.takeIf { isOurs(purchase) }, failure = e)
        }
    }
}
