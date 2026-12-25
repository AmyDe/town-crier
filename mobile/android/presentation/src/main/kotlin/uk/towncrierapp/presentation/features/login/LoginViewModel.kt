package uk.towncrierapp.presentation.features.login

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.auth.AuthScreen
import uk.towncrierapp.domain.auth.AuthSession
import uk.towncrierapp.domain.auth.AuthenticationService
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.presentation.errors.userCopy

/**
 * Interactive sign-in. [onSignedIn] receives the new session, also for a sign-in whose screen was destroyed while
 * the browser was open.
 */
public class LoginViewModel(
    private val authService: AuthenticationService,
    private val onSignedIn: suspend (AuthSession) -> Unit,
) : ViewModel() {
    private val _uiState = MutableStateFlow(LoginUiState())
    public val uiState: StateFlow<LoginUiState> = _uiState.asStateFlow()

    init {
        viewModelScope.launch {
            while (true) finish { authService.awaitRestoredSignIn() }
        }
    }

    public fun login(screen: AuthScreen = AuthScreen.LogIn) {
        if (_uiState.value.isLoading) return
        _uiState.value = LoginUiState(isLoading = true)
        viewModelScope.launch { finish { authService.login(screen) } }
    }

    @Suppress("SwallowedException")
    // A closed browser is not a failure, so there is nothing to report.
    private suspend fun finish(signIn: suspend () -> AuthSession) {
        try {
            onSignedIn(signIn())
            _uiState.value = LoginUiState()
        } catch (e: CancellationException) {
            throw e
        } catch (e: DomainError.AuthenticationCancelled) {
            _uiState.value = LoginUiState()
        } catch (e: DomainError) {
            _uiState.value = LoginUiState(errorMessageRes = e.userCopy().messageRes)
        }
    }
}
