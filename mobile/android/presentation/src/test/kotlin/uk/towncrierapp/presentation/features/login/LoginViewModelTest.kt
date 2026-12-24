package uk.towncrierapp.presentation.features.login

import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.AuthSession
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.auth.anAuthSession
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.R
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull

@ExtendWith(MainDispatcherExtension::class)
class LoginViewModelTest {
    private val signedIn = mutableListOf<AuthSession>()

    private fun makeSut(authService: FakeAuthenticationService = FakeAuthenticationService()) =
        LoginViewModel(authService, onSignedIn = { signedIn += it })

    @Test
    fun `initial state is idle with no error`() {
        val state = makeSut().uiState.value

        assertFalse(state.isLoading)
        assertNull(state.errorMessageRes)
    }

    @Test
    fun `a successful login hands the session on once and leaves the screen reset`() {
        val session = anAuthSession(accessToken = "new")
        val authService = FakeAuthenticationService().apply { loginResult = Result.success(session) }
        val viewModel = makeSut(authService)

        viewModel.login()

        assertEquals(listOf(session), signedIn)
        assertEquals(LoginUiState(), viewModel.uiState.value)
    }

    @Test
    fun `login failure surfaces the sign-in-failed caption and hands nothing on`() {
        val authService =
            FakeAuthenticationService().apply {
                loginResult = Result.failure(DomainError.AuthenticationFailed("cancelled"))
            }
        val viewModel = makeSut(authService)

        viewModel.login()

        assertEquals(R.string.login_error_authentication_failed, viewModel.uiState.value.errorMessageRes)
        assertEquals(emptyList(), signedIn)
    }

    @Test
    fun `an expired session is explained on the login screen`() {
        val state = LoginUiState().showingExpiry(true)

        assertEquals(R.string.login_error_session_expired, state.errorMessageRes)
    }

    @Test
    fun `a failed sign-in replaces the expiry explanation`() {
        val state = LoginUiState(errorMessageRes = R.string.login_error_authentication_failed).showingExpiry(true)

        assertEquals(R.string.login_error_authentication_failed, state.errorMessageRes)
    }

    @Test
    fun `a plain signed-out screen shows no explanation`() {
        assertNull(LoginUiState().showingExpiry(false).errorMessageRes)
    }
}
