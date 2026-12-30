package uk.towncrierapp.presentation.features.paywall

import kotlinx.coroutines.async
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withTimeoutOrNull
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.profile.ServerProfile
import uk.towncrierapp.domain.profile.UserProfileRepository
import uk.towncrierapp.domain.subscriptions.BoughtPlanStore
import uk.towncrierapp.domain.subscriptions.PurchaseSync
import uk.towncrierapp.domain.subscriptions.PurchaseSyncResult
import uk.towncrierapp.domain.subscriptions.SubscriptionProduct
import uk.towncrierapp.domain.subscriptions.SubscriptionServer
import uk.towncrierapp.domain.subscriptions.SubscriptionStore
import kotlin.time.Duration.Companion.seconds

private val PROFILE_TIMEOUT = 3.seconds
private val PRODUCTS_TIMEOUT = 10.seconds

/** Everything the paywall needs to know before it offers a plan. */
internal data class Storefront(
    val products: List<SubscriptionProduct>,
    val profile: ServerProfile?,
    val purchases: PurchaseSyncResult,
    val isSellingEnabled: Boolean,
)

/** Reads the plans on sale and what limits selling them to one account. */
public class PaywallCatalog(
    private val store: SubscriptionStore,
    private val server: SubscriptionServer,
    private val sync: PurchaseSync,
    private val profiles: UserProfileRepository,
    internal val boughtPlans: BoughtPlanStore,
) {
    /** `null` when Play offers no plans. */
    internal suspend fun load(): Storefront? =
        coroutineScope {
            val profile = async { profile() }
            val enabled = async { isSellingEnabled() }
            val products = products()
            if (products.isEmpty()) {
                profile.cancel()
                enabled.cancel()
                return@coroutineScope null
            }
            val read = profile.await()
            var purchases = sync.run(read?.appAccountToken)
            if (!purchases.storeRead) purchases = sync.run(read?.appAccountToken)
            Storefront(
                products,
                read,
                purchases,
                // Unread or unattributed purchases could hide a subscription, and a second sale would charge twice.
                enabled.await() &&
                    purchases.storeRead &&
                    !purchases.unconfirmed &&
                    purchases.failure != DomainError.BillingUnavailable,
            )
        }

    @Suppress("SwallowedException")
    private suspend fun products(): List<SubscriptionProduct> =
        withTimeoutOrNull(PRODUCTS_TIMEOUT) {
            try {
                store.products()
            } catch (e: DomainError) {
                emptyList()
            }
        }.orEmpty()

    @Suppress("SwallowedException")
    // The profile only narrows the offer, so a slow or failed read must not hold the paywall up.
    private suspend fun profile(): ServerProfile? =
        withTimeoutOrNull(PROFILE_TIMEOUT) {
            try {
                profiles.fetchProfile()
            } catch (e: DomainError) {
                null
            }
        }

    @Suppress("SwallowedException")
    private suspend fun isSellingEnabled(): Boolean =
        try {
            server.isPlayBillingAvailable()
        } catch (e: DomainError) {
            false
        }
}
