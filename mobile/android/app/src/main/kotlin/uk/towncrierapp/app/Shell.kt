package uk.towncrierapp.app

import androidx.navigation.NavHostController
import kotlinx.coroutines.flow.StateFlow
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.features.LeaveGuard
import uk.towncrierapp.presentation.session.AccountEntities
import uk.towncrierapp.presentation.session.AccountScope
import uk.towncrierapp.presentation.session.AccountViewModel

/** What the signed-in shell gives every feature's nav graph. */
internal class Shell(
    val appGraph: AppGraph,
    val account: AccountScope,
    val entities: AccountEntities,
    /** The account's tier and the plans screen, which covers the current screen and leaves its state alone. */
    val session: AccountViewModel,
    val navController: NavHostController,
    val leaveGuard: LeaveGuard,
) {
    val tier: StateFlow<SubscriptionTier> get() = session.coordinator.subscriptionTier

    fun openSettings() {
        navController.navigate(SettingsDestination)
    }
}
