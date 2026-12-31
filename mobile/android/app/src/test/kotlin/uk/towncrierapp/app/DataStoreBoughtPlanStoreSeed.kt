package uk.towncrierapp.app

import uk.towncrierapp.data.subscriptions.DataStoreBoughtPlanStore
import uk.towncrierapp.domain.subscriptions.SubscriptionPeriod

internal object DataStoreBoughtPlanStoreSeed : AccountSeed<DataStoreBoughtPlanStore> {
    override suspend fun write(store: DataStoreBoughtPlanStore) = store.write(SubscriptionPeriod.ANNUAL)

    override suspend fun isErased(store: DataStoreBoughtPlanStore) = store.read() == null
}
