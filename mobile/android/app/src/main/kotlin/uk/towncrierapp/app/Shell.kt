package uk.towncrierapp.app

import androidx.navigation.NavHostController
import kotlinx.coroutines.flow.StateFlow
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.features.LeaveGuard
import uk.towncrierapp.presentation.session.AccountEntities
import uk.towncrierapp.presentation.session.AccountScope

/** What the signed-in shell gives every feature's nav graph. */
internal class Shell(
    val appGraph: AppGraph,
    val account: AccountScope,
    val entities: AccountEntities,
    val tier: StateFlow<SubscriptionTier>,
    val navController: NavHostController,
    val leaveGuard: LeaveGuard,
) {
    fun openSettings() {
        navController.navigate(SettingsDestination)
    }
}
