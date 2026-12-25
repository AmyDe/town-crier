package uk.towncrierapp.presentation.features.login

import kotlinx.coroutines.CompletableDeferred
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.AuthScreen
import uk.towncrierapp.domain.auth.AuthSession
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.auth.anAuthSession
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.session.SessionHarness
import uk.towncrierapp.presentation.session.SessionState
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertIs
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

        assertEquals(R.string.error_message_sign_in_failed, viewModel.uiState.value.errorMessageRes)
        assertEquals(emptyList(), signedIn)
    }

    @Test
    fun `creating an account opens the browser at sign-up and signing in opens it at log in`() {
        val authService = FakeAuthenticationService()
        val viewModel = makeSut(authService)

        viewModel.login(AuthScreen.SignUp)
        viewModel.login(AuthScreen.LogIn)

        assertEquals(listOf(AuthScreen.SignUp, AuthScreen.LogIn), authService.loginCalls)
    }

    @Test
    fun `two fast taps open one browser`() {
        val gate = CompletableDeferred<Unit>()
        val authService = FakeAuthenticationService().apply { loginGate = gate }
        val viewModel = makeSut(authService)

        viewModel.login(AuthScreen.LogIn)
        viewModel.login(AuthScreen.SignUp)
        gate.complete(Unit)

        assertEquals(listOf(AuthScreen.LogIn), authService.loginCalls)
        assertEquals(1, signedIn.size)
    }

    @Test
    fun `closing the browser shows nothing and allows another try`() {
        val authService =
            FakeAuthenticationService().apply { loginResult = Result.failure(DomainError.AuthenticationCancelled) }
        val viewModel = makeSut(authService)

        viewModel.login()

        assertEquals(LoginUiState(), viewModel.uiState.value)
        assertEquals(emptyList(), signedIn)
    }

    @Test
    fun `a sign-in restored after its screen was destroyed reaches the new screen once`() {
        val session = anAuthSession(accessToken = "restored")
        val authService = FakeAuthenticationService()
        makeSut(authService)

        authService.restoredSignIns.trySend(Result.success(session))

        assertEquals(listOf(session), signedIn)
    }

    @Test
    fun `a restored sign-in that failed shows the message`() {
        val authService = FakeAuthenticationService()
        val viewModel = makeSut(authService)

        authService.restoredSignIns.trySend(Result.failure(DomainError.AuthenticationFailed("denied")))

        assertEquals(R.string.error_message_sign_in_failed, viewModel.uiState.value.errorMessageRes)
        assertEquals(emptyList(), signedIn)
    }

    @Test
    fun `a restored sign-in signs in through the session controller`() {
        val harness = SessionHarness()
        LoginViewModel(harness.authService, harness.controller::signedIn)

        harness.authService.restoredSignIns.trySend(Result.success(anAuthSession()))

        assertIs<SessionState.SignedIn>(harness.controller.state.value)
    }

    @Test
    fun `an expired session is explained on the login screen`() {
        val state = LoginUiState().showingExpiry(true)

        assertEquals(R.string.error_message_session_expired, state.errorMessageRes)
    }

    @Test
    fun `a failed sign-in replaces the expiry explanation`() {
        val state = LoginUiState(errorMessageRes = R.string.error_message_sign_in_failed).showingExpiry(true)

        assertEquals(R.string.error_message_sign_in_failed, state.errorMessageRes)
    }

    @Test
    fun `a plain signed-out screen shows no explanation`() {
        assertNull(LoginUiState().showingExpiry(false).errorMessageRes)
    }
}
