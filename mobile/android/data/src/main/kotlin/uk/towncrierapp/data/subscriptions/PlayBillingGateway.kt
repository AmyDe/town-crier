package uk.towncrierapp.data.subscriptions

import android.content.Context
import com.android.billingclient.api.BillingClient
import com.android.billingclient.api.BillingClientStateListener
import com.android.billingclient.api.BillingFlowParams
import com.android.billingclient.api.BillingFlowParams.ProductDetailsParams.SubscriptionProductReplacementParams
import com.android.billingclient.api.BillingResult
import com.android.billingclient.api.PendingPurchasesParams
import com.android.billingclient.api.ProductDetails
import com.android.billingclient.api.Purchase
import com.android.billingclient.api.QueryProductDetailsParams
import com.android.billingclient.api.QueryPurchasesParams
import com.android.billingclient.api.queryProductDetails
import com.android.billingclient.api.queryPurchasesAsync
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.CoroutineDispatcher
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.channels.BufferOverflow
import kotlinx.coroutines.flow.MutableSharedFlow
import kotlinx.coroutines.flow.SharedFlow
import kotlinx.coroutines.flow.asSharedFlow
import kotlinx.coroutines.suspendCancellableCoroutine
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import kotlinx.coroutines.withContext
import uk.towncrierapp.data.auth.CurrentActivityProvider
import uk.towncrierapp.domain.subscriptions.ReplacementMode
import uk.towncrierapp.domain.subscriptions.SubscriptionStore
import kotlin.coroutines.resume
import com.android.billingclient.api.BillingFlowParams.ProductDetailsParams.SubscriptionProductReplacementParams.ReplacementMode as PlayReplacementMode

/** The Google Play [SubscriptionStore]. It connects to Play on first use. */
public fun playSubscriptionStore(
    context: Lazy<Context>,
    activityProvider: CurrentActivityProvider,
): SubscriptionStore = PlaySubscriptionStore(PlayBillingGateway(context, activityProvider))

internal class PlayBillingGateway(
    private val context: Lazy<Context>,
    private val activityProvider: CurrentActivityProvider,
    // A provider, so that building the gateway needs no main dispatcher.
    private val mainDispatcher: () -> CoroutineDispatcher = { Dispatchers.Main.immediate },
) : BillingGateway {
    private val changes =
        MutableSharedFlow<Unit>(extraBufferCapacity = 1, onBufferOverflow = BufferOverflow.DROP_OLDEST)
    override val updates: SharedFlow<Unit> = changes.asSharedFlow()

    private val connecting = Mutex()
    private val details = mutableMapOf<String, ProductDetails>()
    private var awaitingLaunch: CompletableDeferred<GatewayResult>? = null

    private val client: BillingClient by lazy {
        BillingClient
            .newBuilder(context.value)
            .setListener(::onPurchasesUpdated)
            .enablePendingPurchases(PendingPurchasesParams.newBuilder().enableOneTimeProducts().build())
            .enableAutoServiceReconnection()
            .build()
    }

    override suspend fun products(
        productIds: List<String>,
        subscriptions: Boolean,
    ): List<GatewayProduct>? {
        if (!connect()) return null
        val wanted =
            productIds.map {
                QueryProductDetailsParams.Product
                    .newBuilder()
                    .setProductId(it)
                    .setProductType(type(subscriptions))
                    .build()
            }
        val result = client.queryProductDetails(QueryProductDetailsParams.newBuilder().setProductList(wanted).build())
        if (!result.billingResult.isOk) return null
        val found = result.productDetailsList.orEmpty()
        found.forEach { details[it.productId] = it }
        return found.map { it.toGateway() }
    }

    override suspend fun purchases(subscriptions: Boolean): List<GatewayPurchase>? {
        if (!connect()) return null
        val params = QueryPurchasesParams.newBuilder().setProductType(type(subscriptions))
        if (subscriptions) params.includeSuspendedSubscriptions(true)
        val result = client.queryPurchasesAsync(params.build())
        if (!result.billingResult.isOk) return null
        return result.purchasesList.mapNotNull { it.toGateway() }
    }

    override suspend fun launch(request: GatewayLaunch): GatewayResult {
        val product = details[request.productId]
        if (product == null || !connect()) return GatewayResult.Failed
        val outcome = CompletableDeferred<GatewayResult>()
        val started =
            withContext(mainDispatcher()) {
                val activity = activityProvider.currentActivity() ?: return@withContext false
                awaitingLaunch?.complete(GatewayResult.Cancelled)
                awaitingLaunch = outcome
                client.launchBillingFlow(activity, flowParams(product, request)).isOk
            }
        if (!started) return GatewayResult.Failed
        return outcome.await()
    }

    private fun flowParams(
        product: ProductDetails,
        request: GatewayLaunch,
    ): BillingFlowParams {
        val item = BillingFlowParams.ProductDetailsParams.newBuilder().setProductDetails(product)
        request.offerToken?.let(item::setOfferToken)
        val params = BillingFlowParams.newBuilder()
        request.accountId?.let(params::setObfuscatedAccountId)
        if (request.oldProductId != null && request.oldPurchaseToken != null && request.replacementMode != null) {
            item.setSubscriptionProductReplacementParams(
                SubscriptionProductReplacementParams
                    .newBuilder()
                    .setOldProductId(request.oldProductId)
                    .setReplacementMode(request.replacementMode.toPlay())
                    .build(),
            )
            params.setSubscriptionUpdateParams(
                BillingFlowParams.SubscriptionUpdateParams
                    .newBuilder()
                    .setOldPurchaseToken(request.oldPurchaseToken)
                    .build(),
            )
        }
        return params.setProductDetailsParamsList(listOf(item.build())).build()
    }

    private fun onPurchasesUpdated(
        result: BillingResult,
        purchases: List<Purchase>?,
    ) {
        val outcome =
            when (result.responseCode) {
                BillingClient.BillingResponseCode.OK -> {
                    GatewayResult.Completed(purchases.orEmpty().mapNotNull { it.toGateway() })
                }

                BillingClient.BillingResponseCode.USER_CANCELED -> {
                    GatewayResult.Cancelled
                }

                else -> {
                    GatewayResult.Failed
                }
            }
        val waiting = awaitingLaunch
        awaitingLaunch = null
        if (waiting?.complete(outcome) != true && outcome is GatewayResult.Completed) changes.tryEmit(Unit)
    }

    private suspend fun connect(): Boolean =
        connecting.withLock {
            if (client.isReady) return true
            suspendCancellableCoroutine { continuation ->
                client.startConnection(
                    object : BillingClientStateListener {
                        override fun onBillingSetupFinished(billingResult: BillingResult) {
                            if (continuation.isActive) continuation.resume(billingResult.isOk)
                        }

                        override fun onBillingServiceDisconnected() {
                            if (continuation.isActive) continuation.resume(false)
                        }
                    },
                )
            }
        }
}

private val BillingResult.isOk: Boolean get() = responseCode == BillingClient.BillingResponseCode.OK

private fun type(subscriptions: Boolean): String =
    if (subscriptions) BillingClient.ProductType.SUBS else BillingClient.ProductType.INAPP

private fun ReplacementMode.toPlay(): Int =
    when (this) {
        ReplacementMode.CHARGE_PRORATED_PRICE -> PlayReplacementMode.CHARGE_PRORATED_PRICE
        ReplacementMode.CHARGE_FULL_PRICE -> PlayReplacementMode.CHARGE_FULL_PRICE
        ReplacementMode.WITHOUT_PRORATION -> PlayReplacementMode.WITHOUT_PRORATION
        ReplacementMode.DEFERRED -> PlayReplacementMode.DEFERRED
    }

private fun ProductDetails.toGateway(): GatewayProduct {
    val subscription =
        subscriptionOfferDetails.orEmpty().map { offer ->
            GatewayOffer(
                offer.offerToken,
                offer.basePlanId,
                offer.offerId,
                offer.pricingPhases.pricingPhaseList.map {
                    GatewayPhase(
                        it.formattedPrice,
                        it.priceAmountMicros,
                        it.priceCurrencyCode,
                        it.billingPeriod,
                        it.billingCycleCount,
                    )
                },
            )
        }
    val oneTime =
        oneTimePurchaseOfferDetailsList.orEmpty().map {
            GatewayOffer(
                it.offerToken,
                basePlanId = null,
                offerId = null,
                listOf(GatewayPhase(it.formattedPrice, it.priceAmountMicros, it.priceCurrencyCode, "", 0)),
            )
        }
    return GatewayProduct(productId, subscription + oneTime)
}

private fun Purchase.toGateway(): GatewayPurchase? {
    val productId = products.firstOrNull() ?: return null
    return GatewayPurchase(
        productId,
        purchaseToken,
        accountIdentifiers?.obfuscatedAccountId,
        isPending = purchaseState != Purchase.PurchaseState.PURCHASED,
        isSuspended = isSuspended,
        isAcknowledged = isAcknowledged,
        isAutoRenewing = isAutoRenewing,
    )
}
