package uk.towncrierapp.domain.subscriptions

import kotlinx.coroutines.flow.MutableSharedFlow
import uk.towncrierapp.domain.auth.DomainError

class FakeSubscriptionStore(
    var products: List<SubscriptionProduct> = emptyList(),
    var purchases: List<StorePurchase> = emptyList(),
) : SubscriptionStore {
    data class PurchaseCall(
        val product: SubscriptionProduct,
        val accountToken: String?,
        val replacing: Replacement?,
    )

    override val updates = MutableSharedFlow<Unit>(extraBufferCapacity = 1)
    val purchaseCalls = mutableListOf<PurchaseCall>()
    var productsFailure: DomainError? = null
    var purchasesFailure: DomainError? = null
    var purchaseFailure: DomainError? = null
    var purchaseResult: StorePurchase? = null
    var beforeProducts: suspend () -> Unit = {}
    var beforePurchases: suspend () -> Unit = {}

    override suspend fun products(): List<SubscriptionProduct> {
        beforeProducts()
        productsFailure?.let { throw it }
        return products
    }

    override suspend fun purchases(): List<StorePurchase> {
        beforePurchases()
        purchasesFailure?.let { throw it }
        return purchases
    }

    override suspend fun purchase(
        product: SubscriptionProduct,
        accountToken: String?,
        replacing: Replacement?,
    ): StorePurchase? {
        purchaseCalls += PurchaseCall(product, accountToken, replacing)
        purchaseFailure?.let { throw it }
        purchaseResult?.let { purchases = purchases + it }
        return purchaseResult
    }
}
