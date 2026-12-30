package uk.towncrierapp.presentation.features.paywall

import androidx.lifecycle.ViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import uk.towncrierapp.domain.notifications.NotificationPermission
import uk.towncrierapp.domain.subscriptions.SubscriptionPeriod
import uk.towncrierapp.domain.subscriptions.SubscriptionProduct
import uk.towncrierapp.domain.subscriptions.SubscriptionTier

/** Drives the paywall: the plans, buying one and restoring. */
public class PaywallViewModel(
    private val catalog: PaywallCatalog,
    private val purchases: PurchaseFlow,
    private val notificationPermission: NotificationPermission,
    private val tier: StateFlow<SubscriptionTier>,
) : ViewModel() {
    private val _uiState = MutableStateFlow(PaywallUiState())
    public val uiState: StateFlow<PaywallUiState> = _uiState.asStateFlow()

    public fun load(): Unit = TODO()

    public fun selectPeriod(period: SubscriptionPeriod): Unit = TODO()

    public fun buy(product: SubscriptionProduct): Unit = TODO()

    public fun restore(): Unit = TODO()

    public fun dismissPrompt(): Unit = TODO()

    public fun onNotificationPromptShown(): Unit = TODO()
}
