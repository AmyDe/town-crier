package uk.towncrierapp.app

import androidx.lifecycle.ViewModel
import uk.towncrierapp.data.subscriptions.ApiSubscriptionServer
import uk.towncrierapp.data.subscriptions.DataStoreBoughtPlanStore
import uk.towncrierapp.data.subscriptions.playSubscriptionStore
import uk.towncrierapp.domain.subscriptions.BoughtPlanStore
import uk.towncrierapp.domain.subscriptions.PurchaseSync
import uk.towncrierapp.domain.subscriptions.SubscriptionServer
import uk.towncrierapp.domain.subscriptions.SubscriptionStore

/** Google Play billing. */
internal class BillingGraph(
    core: AppCore,
) {
    val store: SubscriptionStore = playSubscriptionStore(core.platform.context, core.platform.activityProvider)

    val server: SubscriptionServer = ApiSubscriptionServer(core.apiClient)

    val boughtPlans: BoughtPlanStore = core.storage.accountStore(::DataStoreBoughtPlanStore) { clear() }

    /** One per signed-in account: it remembers which purchases belong to someone else. */
    fun newPurchaseSync(): PurchaseSync = PurchaseSync(store, server)
}

/** Holds one account's [PurchaseSync] across configuration changes. */
internal class AccountPurchases(
    val sync: PurchaseSync,
) : ViewModel()
