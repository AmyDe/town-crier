package uk.towncrierapp.data.auth

import com.auth0.android.authentication.AuthenticationException
import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.auth.AuthScreen
import uk.towncrierapp.domain.auth.DomainError
import kotlin.test.assertEquals
import kotlin.test.assertIs

class Auth0WebAuthParametersTest {
    @Test
    fun `log in sends no extra parameters`() {
        assertEquals(emptyMap(), webAuthParameters(AuthScreen.LogIn))
    }

    @Test
    fun `sign up asks for the sign-up page`() {
        assertEquals(mapOf("screen_hint" to "signup"), webAuthParameters(AuthScreen.SignUp))
    }

    @Test
    fun `closing the browser is a cancellation`() {
        val error = AuthenticationException("a0.authentication_canceled", "closed")

        assertEquals(DomainError.AuthenticationCancelled, error.toSignInError())
    }

    @Test
    fun `any other SDK failure is an authentication failure`() {
        val error = AuthenticationException("access_denied", "denied")

        assertIs<DomainError.AuthenticationFailed>(error.toSignInError())
    }
}
