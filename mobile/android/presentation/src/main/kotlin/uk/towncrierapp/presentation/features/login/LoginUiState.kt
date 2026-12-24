package uk.towncrierapp.presentation.features.login

import androidx.annotation.StringRes
import uk.towncrierapp.presentation.R

/**
 * Login screen state. [errorMessageRes] is a resource id rather than a raw
 * string — user-facing copy stays a `:presentation` resource, never baked
 * into the ViewModel.
 */
public data class LoginUiState(
    val isLoading: Boolean = false,
    @StringRes val errorMessageRes: Int? = null,
)

/** Explains an expired session, unless there is a newer error to show. */
internal fun LoginUiState.showingExpiry(sessionExpired: Boolean): LoginUiState =
    if (sessionExpired && errorMessageRes == null) {
        copy(errorMessageRes = R.string.error_message_session_expired)
    } else {
        this
    }
