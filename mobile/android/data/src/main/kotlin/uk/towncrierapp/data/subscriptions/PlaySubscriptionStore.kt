package uk.towncrierapp.data.subscriptions

import kotlinx.coroutines.flow.Flow
import uk.towncrierapp.domain.subscriptions.Replacement
import uk.towncrierapp.domain.subscriptions.StorePurchase
import uk.towncrierapp.domain.subscriptions.SubscriptionProduct
import uk.towncrierapp.domain.subscriptions.SubscriptionStore

internal class PlaySubscriptionStore(
    private val gateway: BillingGateway,
) : SubscriptionStore {
    override val updates: Flow<Unit> get() = gateway.updates

    override suspend fun products(): List<SubscriptionProduct> = TODO()

    override suspend fun purchases(): List<StorePurchase> = TODO()

    override suspend fun purchase(
        product: SubscriptionProduct,
        accountToken: String?,
        replacing: Replacement?,
    ): StorePurchase? = TODO()
}
