package uk.towncrierapp.presentation.features.settings

import kotlinx.coroutines.flow.StateFlow
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.StorePurchase
import uk.towncrierapp.domain.subscriptions.SubscriptionStore
import uk.towncrierapp.domain.subscriptions.SubscriptionTier

/** The resolved tier, and the purchases Google Play holds on this device. */
public class SettingsPlanSource(
    public val tier: StateFlow<SubscriptionTier>,
    private val store: SubscriptionStore,
) {
    /** Empty when Play cannot be read. */
    @Suppress("SwallowedException")
    internal suspend fun playPurchases(): List<StorePurchase> =
        try {
            store.purchases()
        } catch (e: DomainError) {
            emptyList()
        }
}
