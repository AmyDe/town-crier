package uk.towncrierapp.data.subscriptions

import kotlinx.coroutines.flow.Flow
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.PlayProductIds
import uk.towncrierapp.domain.subscriptions.Replacement
import uk.towncrierapp.domain.subscriptions.StorePurchase
import uk.towncrierapp.domain.subscriptions.SubscriptionPeriod
import uk.towncrierapp.domain.subscriptions.SubscriptionProduct
import uk.towncrierapp.domain.subscriptions.SubscriptionStore
import java.time.Period

private const val MONTHLY_PLAN = "monthly"
private const val ANNUAL_PLAN = "annual"
private const val DAYS_PER_MONTH = 30
private const val DAYS_PER_YEAR = 365

/** A plan together with the Play offer that buys it. */
private data class Sellable(
    val product: SubscriptionProduct,
    val offerToken: String?,
)

/** [SubscriptionStore] over Google Play. Play only returns offers the user is eligible for. */
internal class PlaySubscriptionStore(
    private val gateway: BillingGateway,
) : SubscriptionStore {
    override val updates: Flow<Unit> get() = gateway.updates

    override suspend fun products(): List<SubscriptionProduct> = sellable().map { it.product }

    override suspend fun purchases(): List<StorePurchase> {
        val subscriptions = gateway.purchases(subscriptions = true) ?: throw DomainError.PurchaseFailed
        val oneTime = gateway.purchases(subscriptions = false) ?: throw DomainError.PurchaseFailed
        return (subscriptions + oneTime).map { it.toDomain() }
    }

    override suspend fun purchase(
        product: SubscriptionProduct,
        accountToken: String?,
        replacing: Replacement?,
    ): StorePurchase? {
        val offer =
            sellable().firstOrNull {
                it.product.productId == product.productId && it.product.basePlanId == product.basePlanId
            } ?: throw DomainError.ProductNotFound
        val launch =
            GatewayLaunch(
                product.productId,
                offer.offerToken,
                accountToken,
                replacing?.oldProductId,
                replacing?.oldPurchaseToken,
                replacing?.mode,
            )
        return when (val result = gateway.launch(launch)) {
            is GatewayResult.Completed -> result.purchases.firstOrNull { it.productId == product.productId }?.toDomain()
            GatewayResult.Cancelled -> throw DomainError.PurchaseCancelled
            GatewayResult.Failed -> throw DomainError.PurchaseFailed
        }
    }

    private suspend fun sellable(): List<Sellable> {
        val subscriptions =
            gateway.products(listOf(PlayProductIds.PERSONAL, PlayProductIds.PRO), subscriptions = true)
                ?: throw DomainError.PurchaseFailed
        val oneTime =
            gateway.products(listOf(PlayProductIds.LIFETIME), subscriptions = false)
                ?: throw DomainError.PurchaseFailed
        return (subscriptions.flatMap { it.basePlans() } + oneTime.mapNotNull { it.lifetime() })
            .sortedWith(compareBy({ it.product.tier }, { it.product.period }))
    }
}

private fun GatewayProduct.basePlans(): List<Sellable> =
    offers.groupBy { it.basePlanId }.mapNotNull { (basePlan, offers) ->
        val period =
            when (basePlan) {
                MONTHLY_PLAN -> SubscriptionPeriod.MONTHLY
                ANNUAL_PLAN -> SubscriptionPeriod.ANNUAL
                else -> return@mapNotNull null
            }
        val trial = offers.firstOrNull { offer -> offer.phases.any { it.priceMicros == 0L } }
        val chosen = trial ?: offers.firstOrNull { it.offerId == null } ?: return@mapNotNull null
        sellable(chosen, basePlan, period, trial?.trialDays())
    }

private fun GatewayProduct.lifetime(): Sellable? =
    offers.firstOrNull()?.let { sellable(it, basePlanId = null, SubscriptionPeriod.LIFETIME, trialDays = null) }

private fun GatewayProduct.sellable(
    offer: GatewayOffer,
    basePlanId: String?,
    period: SubscriptionPeriod,
    trialDays: Int?,
): Sellable? {
    val tier = PlayProductIds.tierOf(productId) ?: return null
    // The last phase is the price that recurs once any introductory phase ends.
    val price = offer.phases.lastOrNull() ?: return null
    val product =
        SubscriptionProduct(
            productId,
            basePlanId,
            tier,
            period,
            price.formattedPrice,
            price.priceMicros,
            price.currencyCode,
            trialDays,
        )
    return Sellable(product, offer.offerToken)
}

private fun GatewayOffer.trialDays(): Int? {
    val free = phases.firstOrNull { it.priceMicros == 0L } ?: return null
    val length = Period.parse(free.billingPeriod)
    val days = length.days + length.months * DAYS_PER_MONTH + length.years * DAYS_PER_YEAR
    return (days * free.cycles.coerceAtLeast(1)).takeIf { it > 0 }
}

private fun GatewayPurchase.toDomain(): StorePurchase =
    StorePurchase(productId, purchaseToken, accountId, isPending, isSuspended, isAcknowledged, isAutoRenewing)
