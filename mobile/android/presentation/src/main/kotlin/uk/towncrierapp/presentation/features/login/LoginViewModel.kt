package uk.towncrierapp.presentation.features.login

import androidx.annotation.StringRes
import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.auth.AuthSession
import uk.towncrierapp.domain.auth.AuthenticationService
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.presentation.R

/** Interactive sign-in. [onSignedIn] receives the new session. */
public class LoginViewModel(
    private val authService: AuthenticationService,
    private val onSignedIn: suspend (AuthSession) -> Unit,
) : ViewModel() {
    private val _uiState = MutableStateFlow(LoginUiState())
    public val uiState: StateFlow<LoginUiState> = _uiState.asStateFlow()

    public fun login() {
        viewModelScope.launch {
            _uiState.update { it.copy(isLoading = true, errorMessageRes = null) }
            try {
                onSignedIn(authService.login())
                _uiState.value = LoginUiState()
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                _uiState.update { it.copy(isLoading = false, errorMessageRes = errorMessageRes(e)) }
            }
        }
    }

    @StringRes
    private fun errorMessageRes(error: DomainError): Int =
        when (error) {
            is DomainError.AuthenticationFailed -> R.string.login_error_authentication_failed
            DomainError.SessionExpired -> R.string.login_error_session_expired
            else -> R.string.login_error_generic
        }
}
