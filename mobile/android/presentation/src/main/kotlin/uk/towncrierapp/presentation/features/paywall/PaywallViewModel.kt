package uk.towncrierapp.presentation.features.paywall

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.notifications.NotificationPermission
import uk.towncrierapp.domain.notifications.NotificationPermissionStatus
import uk.towncrierapp.domain.subscriptions.Buyer
import uk.towncrierapp.domain.subscriptions.PlayProductIds
import uk.towncrierapp.domain.subscriptions.PurchaseSyncResult
import uk.towncrierapp.domain.subscriptions.SubscriptionPeriod
import uk.towncrierapp.domain.subscriptions.SubscriptionProduct
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.subscriptions.annualSavingPercent
import uk.towncrierapp.domain.subscriptions.isCurrentPlan
import uk.towncrierapp.presentation.subscriptions.paymentNotice

/** Drives the paywall: the plans, buying one and restoring. */
public class PaywallViewModel(
    private val catalog: PaywallCatalog,
    private val purchases: PurchaseFlow,
    private val notificationPermission: NotificationPermission,
    private val tier: StateFlow<SubscriptionTier>,
) : ViewModel() {
    private val _uiState = MutableStateFlow(PaywallUiState())
    public val uiState: StateFlow<PaywallUiState> = _uiState.asStateFlow()

    private var storefront: Storefront? = null
    private var boughtPeriod: SubscriptionPeriod? = null

    /** Forgets this visit, so the next one reads the plans again. */
    public fun onClosed() {
        storefront = null
        _uiState.value = PaywallUiState()
    }

    public fun loadIfNeeded() {
        if (storefront == null) load()
    }

    /** Reads the plans; also the retry after a failure. */
    public fun load() {
        viewModelScope.launch {
            _uiState.update { it.copy(isLoading = true, loadFailed = false, error = null) }
            val loaded = catalog.load()
            storefront = loaded
            if (loaded == null) {
                _uiState.update { it.copy(isLoading = false, loadFailed = true) }
                return@launch
            }
            boughtPeriod = catalog.boughtPlans.read()
            _uiState.update { it.copy(isLoading = false, selectedPeriod = initialPeriod(loaded)) }
            render()
        }
    }

    public fun selectPeriod(period: SubscriptionPeriod) {
        _uiState.update { it.copy(selectedPeriod = period) }
    }

    public fun buy(product: SubscriptionProduct) {
        val store = storefront ?: return
        act {
            val outcome = purchases.buy(product, store.profile?.appAccountToken, store.purchases.owned)
            when (outcome) {
                PurchaseOutcome.Pending -> {
                    _uiState.update { it.copy(isPurchasePending = true) }
                }

                PurchaseOutcome.Scheduled -> {
                    _uiState.update { it.copy(isPlanChangeScheduled = true) }
                }

                is PurchaseOutcome.Recorded -> {
                    onRecorded(outcome)
                }
            }
        }
    }

    public fun restore() {
        act {
            val result = purchases.restore(storefront?.profile?.appAccountToken)
            adopt(result)
            val failure = if (result.storeRead) result.failure else DomainError.RestoreFailed
            _uiState.update {
                it.copy(
                    error = failure,
                    prompt = PaywallPrompt.CLAIMED_BY_ANOTHER_ACCOUNT.takeIf { result.claimedByAnother },
                )
            }
        }
    }

    public fun dismissPrompt() {
        _uiState.update { it.copy(prompt = null) }
    }

    public fun onNotificationPromptShown() {
        _uiState.update { it.copy(isNotificationPromptDue = false) }
        viewModelScope.launch { notificationPermission.recordRequest() }
    }

    private suspend fun onRecorded(outcome: PurchaseOutcome.Recorded) {
        boughtPeriod = catalog.boughtPlans.read()
        adopt(outcome.result)
        if (outcome.result.claimedByAnother) {
            _uiState.update { it.copy(prompt = PaywallPrompt.CLAIMED_BY_ANOTHER_ACCOUNT) }
            return
        }
        val isDue = notificationPermission.status() == NotificationPermissionStatus.NOT_DETERMINED
        _uiState.update {
            it.copy(
                isNotificationPromptDue = isDue,
                prompt = PaywallPrompt.CANCEL_OLD_SUBSCRIPTION.takeIf { outcome.leftARenewingSubscription },
            )
        }
    }

    @Suppress("SwallowedException")
    // Cancelling the store's screen is a choice, not a failure.
    private fun act(action: suspend () -> Unit) {
        if (_uiState.value.isBusy) return
        _uiState.update {
            it.copy(isBusy = true, error = null, isPurchasePending = false, isPlanChangeScheduled = false)
        }
        viewModelScope.launch {
            try {
                action()
            } catch (e: DomainError.PurchaseCancelled) {
                // See above.
            } catch (e: DomainError) {
                _uiState.update { it.copy(error = e) }
            } finally {
                _uiState.update { it.copy(isBusy = false) }
                render()
            }
        }
    }

    private fun adopt(result: PurchaseSyncResult) {
        if (!result.storeRead) return
        val current = storefront ?: return
        storefront =
            current.copy(
                purchases = result,
                isSellingEnabled = current.isSellingEnabled && result.failure != DomainError.BillingUnavailable,
            )
    }

    private fun initialPeriod(store: Storefront): SubscriptionPeriod {
        val owned = store.purchases.owned
        val ownsLifetime = owned.any { it.isLifetime && it.isUsable } || store.profile?.subscriptionSource?.isLifetime == true
        val ownsPro = owned.any { it.productId == PlayProductIds.PRO && it.isUsable }
        return when {
            ownsLifetime -> SubscriptionPeriod.LIFETIME
            ownsPro -> boughtPeriod ?: SubscriptionPeriod.ANNUAL
            else -> SubscriptionPeriod.ANNUAL
        }
    }

    private fun render() {
        val store = storefront ?: return
        val owned = store.purchases.owned
        val source = store.profile?.subscriptionSource
        val held = owned.firstOrNull { !it.isLifetime && it.isUsable }
        val buyer = Buyer(source, store.profile != null, tier.value, owned)
        val plans =
            store.products.map { product ->
                val heldElsewhere = source?.isLifetime == true && product.tier == SubscriptionTier.PRO
                PlanCard(
                    product,
                    canBuy = store.isSellingEnabled && buyer.canBuy(product),
                    isCurrent = heldElsewhere || isCurrentPlan(product, owned, boughtPeriod),
                )
            }
        _uiState.update { state ->
            state.copy(
                plans = plans,
                savingPercent = annualSavingPercent(store.products),
                notice = paymentNotice(source, playHoldsSubscription = held != null),
                heldSubscriptionProductId = held?.productId,
                isSellingUnavailable = !store.isSellingEnabled,
                isPurchasePending = state.isPurchasePending || owned.any { it.isPending },
            )
        }
    }
}
