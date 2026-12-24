package uk.towncrierapp.presentation.session

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.launch
import uk.towncrierapp.presentation.auth.AuthCoordinator

/**
 * Holds the account's [AuthCoordinator] and runs its signed-in sequence once: not again on Activity
 * recreation, and cancelled with the account.
 */
public class AccountViewModel(
    public val coordinator: AuthCoordinator,
) : ViewModel() {
    init {
        viewModelScope.launch { coordinator.onSignedIn() }
    }
}
