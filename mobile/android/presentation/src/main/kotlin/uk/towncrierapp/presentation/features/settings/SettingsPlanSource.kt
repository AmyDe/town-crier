package uk.towncrierapp.presentation.features.settings

import kotlinx.coroutines.flow.StateFlow
import uk.towncrierapp.domain.subscriptions.PurchaseSync
import uk.towncrierapp.domain.subscriptions.StorePurchase
import uk.towncrierapp.domain.subscriptions.SubscriptionTier

/** The resolved tier, and the account's Google Play purchases. */
public class SettingsPlanSource(
    public val tier: StateFlow<SubscriptionTier>,
    private val purchases: PurchaseSync,
) {
    internal suspend fun playPurchases(): List<StorePurchase> = purchases.owned()
}
