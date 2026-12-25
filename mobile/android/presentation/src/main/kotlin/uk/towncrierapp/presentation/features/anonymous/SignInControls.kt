package uk.towncrierapp.presentation.features.anonymous

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.dp
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.components.PrimaryButton
import uk.towncrierapp.presentation.features.login.LoginUiState

/**
 * A primary and a text button that lead into an account, with a spinner while signing in and the reason when it
 * failed or the session expired. Every signed-out screen that can start a sign-in uses it.
 */
@Composable
internal fun SignInControls(
    login: LoginUiState,
    primaryText: String,
    onPrimaryClick: () -> Unit,
    secondaryText: String,
    onSecondaryClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
        if (login.isLoading) {
            CircularProgressIndicator(
                color = MaterialTheme.colorScheme.primary,
                modifier = Modifier.padding(TownCrierSpacing.md),
            )
        } else {
            PrimaryButton(text = primaryText, onClick = onPrimaryClick)
            TextButton(onClick = onSecondaryClick, modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)) {
                Text(secondaryText, textAlign = TextAlign.Center)
            }
        }
        login.errorMessageRes?.let { errorRes ->
            Text(
                text = stringResource(errorRes),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.error,
                textAlign = TextAlign.Center,
                modifier = Modifier.padding(top = TownCrierSpacing.sm).semantics { liveRegion = LiveRegionMode.Polite },
            )
        }
    }
}
