package uk.towncrierapp.presentation.features.paywall

import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.SubscriptionPeriod
import uk.towncrierapp.domain.subscriptions.SubscriptionProduct
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.subscriptions.PaymentNotice

/** One plan on the paywall. A plan with [canBuy] false shows no button. */
public data class PlanCard(
    val product: SubscriptionProduct,
    val canBuy: Boolean,
    val isCurrent: Boolean,
)

/** An alert the paywall must show. */
public enum class PaywallPrompt { CLAIMED_BY_ANOTHER_ACCOUNT, CANCEL_OLD_SUBSCRIPTION }

/** State for [PaywallScreen]/[PaywallViewModel]. */
public data class PaywallUiState(
    val isLoading: Boolean = true,
    val loadFailed: Boolean = false,
    val plans: List<PlanCard> = emptyList(),
    val selectedPeriod: SubscriptionPeriod = SubscriptionPeriod.ANNUAL,
    val savingPercent: Int? = null,
    val notice: PaymentNotice? = null,
    val isSellingUnavailable: Boolean = false,
    val isPurchasePending: Boolean = false,
    val isPlanChangeScheduled: Boolean = false,
    val isBusy: Boolean = false,
    val error: DomainError? = null,
    val prompt: PaywallPrompt? = null,
    val isNotificationPromptDue: Boolean = false,
    /** The product of the subscription Google Play holds on this device. */
    val heldSubscriptionProductId: String? = null,
) {
    val personal: List<PlanCard> get() = plans.filter { it.product.tier == SubscriptionTier.PERSONAL }
    val proOptions: List<PlanCard> get() = plans.filter { it.product.tier == SubscriptionTier.PRO }
    val selectedPro: PlanCard?
        get() = proOptions.firstOrNull { it.product.period == selectedPeriod } ?: proOptions.firstOrNull()
}
