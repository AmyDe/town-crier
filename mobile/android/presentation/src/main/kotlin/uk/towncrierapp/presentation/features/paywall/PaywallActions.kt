package uk.towncrierapp.presentation.features.paywall

import uk.towncrierapp.domain.subscriptions.SubscriptionPeriod
import uk.towncrierapp.domain.subscriptions.SubscriptionProduct

/** What the paywall's controls do. */
internal data class PaywallActions(
    val onRetry: () -> Unit,
    val onSelectPeriod: (SubscriptionPeriod) -> Unit,
    val onBuy: (SubscriptionProduct) -> Unit,
    val onRestore: () -> Unit,
)
