package uk.towncrierapp.presentation.features.anonymous

import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import uk.towncrierapp.domain.auth.AuthScreen
import uk.towncrierapp.presentation.features.login.LoginUiState

/** The card under an application that a signed-out user is reading. */
@Composable
public fun AnonymousAccountFooter(
    login: LoginUiState,
    onSignInRequested: (AuthScreen) -> Unit,
    modifier: Modifier = Modifier,
) {
    AccountCard(
        login = login,
        onCreateAccountClick = { onSignInRequested(AuthScreen.SignUp) },
        onSignInClick = { onSignInRequested(AuthScreen.LogIn) },
        modifier = modifier,
    )
}
