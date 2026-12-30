package uk.towncrierapp.presentation.session

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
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
    public val isPaywallOpen: StateFlow<Boolean> = MutableStateFlow(false)

    init {
        viewModelScope.launch { coordinator.onSignedIn() }
    }

    public fun openPaywall(): Unit = TODO()

    public fun closePaywall(): Unit = TODO()

    public fun onResume(): Unit = TODO()
}
