package uk.towncrierapp.presentation.session

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import uk.towncrierapp.presentation.auth.AuthCoordinator

/**
 * Holds the account's [AuthCoordinator] and runs its signed-in sequence once: not again on Activity
 * recreation, and cancelled with the account.
 */
public class AccountViewModel(
    public val coordinator: AuthCoordinator,
    private val onPaywallOpened: () -> Unit = {},
) : ViewModel() {
    private var hasResumed = false

    private val _isPaywallOpen = MutableStateFlow(false)
    public val isPaywallOpen: StateFlow<Boolean> = _isPaywallOpen.asStateFlow()

    init {
        viewModelScope.launch { coordinator.onSignedIn() }
    }

    public fun openPaywall() {
        onPaywallOpened()
        _isPaywallOpen.value = true
    }

    public fun closePaywall() {
        _isPaywallOpen.value = false
        refreshTier()
    }

    /** The first resume coincides with sign-in, which resolves the tier itself. */
    public fun onResume() {
        if (hasResumed) refreshTier()
        hasResumed = true
    }

    public fun refreshTier() {
        viewModelScope.launch { coordinator.refreshTier() }
    }
}
