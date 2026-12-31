package uk.towncrierapp.data.subscriptions

import kotlinx.coroutines.flow.Flow
import uk.towncrierapp.domain.subscriptions.ReplacementMode

internal data class GatewayPhase(
    val formattedPrice: String,
    val priceMicros: Long,
    val currencyCode: String,
    /** ISO 8601, such as `P1W`. */
    val billingPeriod: String,
    val cycles: Int,
)

/** One purchasable offer. A one-time product has one, with no base plan. */
internal data class GatewayOffer(
    val offerToken: String?,
    val basePlanId: String?,
    val offerId: String?,
    val phases: List<GatewayPhase>,
)

internal data class GatewayProduct(
    val productId: String,
    val offers: List<GatewayOffer>,
)

internal data class GatewayPurchase(
    val productId: String,
    val purchaseToken: String,
    val accountId: String?,
    val isPending: Boolean,
    val isSuspended: Boolean,
    val isAcknowledged: Boolean,
    val isAutoRenewing: Boolean,
)

internal data class GatewayLaunch(
    val productId: String,
    val offerToken: String?,
    val accountId: String?,
    val oldProductId: String?,
    val oldPurchaseToken: String?,
    val replacementMode: ReplacementMode?,
)

internal sealed interface GatewayResult {
    data class Completed(
        val purchases: List<GatewayPurchase>,
    ) : GatewayResult

    data object Cancelled : GatewayResult

    data object Failed : GatewayResult
}

/** The Play Billing Library, narrowed to what the store needs. It never acknowledges or consumes. */
internal interface BillingGateway {
    val updates: Flow<Unit>

    /** `null` when Play could not be asked. */
    suspend fun products(
        productIds: List<String>,
        subscriptions: Boolean,
    ): List<GatewayProduct>?

    /** `null` when Play could not be asked. */
    suspend fun purchases(subscriptions: Boolean): List<GatewayPurchase>?

    suspend fun launch(request: GatewayLaunch): GatewayResult
}
