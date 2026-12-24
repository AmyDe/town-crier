package uk.towncrierapp.app

import uk.towncrierapp.data.subscriptions.DataStoreSubscriptionTierCache
import uk.towncrierapp.domain.subscriptions.SubscriptionTier

internal object DataStoreSubscriptionTierCacheSeed : AccountSeed<DataStoreSubscriptionTierCache> {
    override suspend fun write(store: DataStoreSubscriptionTierCache) = store.write(SubscriptionTier.PRO)

    override suspend fun isErased(store: DataStoreSubscriptionTierCache) = store.read() == null
}
