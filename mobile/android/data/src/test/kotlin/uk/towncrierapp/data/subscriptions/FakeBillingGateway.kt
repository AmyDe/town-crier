package uk.towncrierapp.data.subscriptions

import kotlinx.coroutines.flow.MutableSharedFlow

internal class FakeBillingGateway : BillingGateway {
    var subscriptionProducts: List<GatewayProduct>? = emptyList()
    var oneTimeProducts: List<GatewayProduct>? = emptyList()
    var subscriptionPurchases: List<GatewayPurchase>? = emptyList()
    var oneTimePurchases: List<GatewayPurchase>? = emptyList()
    var result: GatewayResult = GatewayResult.Completed(emptyList())
    val launches = mutableListOf<GatewayLaunch>()
    val productQueries = mutableListOf<Pair<List<String>, Boolean>>()
    override val updates = MutableSharedFlow<Unit>()

    override suspend fun products(
        productIds: List<String>,
        subscriptions: Boolean,
    ): List<GatewayProduct>? {
        productQueries += productIds to subscriptions
        return if (subscriptions) subscriptionProducts else oneTimeProducts
    }

    override suspend fun purchases(subscriptions: Boolean): List<GatewayPurchase>? =
        if (subscriptions) subscriptionPurchases else oneTimePurchases

    override suspend fun launch(request: GatewayLaunch): GatewayResult {
        launches += request
        return result
    }
}
