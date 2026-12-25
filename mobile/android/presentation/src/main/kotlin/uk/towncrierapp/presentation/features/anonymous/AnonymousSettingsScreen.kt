package uk.towncrierapp.presentation.features.anonymous

import android.content.res.Configuration
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import uk.towncrierapp.domain.auth.AuthScreen
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.Appearance
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.Masthead
import uk.towncrierapp.presentation.designsystem.components.SectionHeader
import uk.towncrierapp.presentation.designsystem.contentWidth
import uk.towncrierapp.presentation.features.login.LoginUiState
import uk.towncrierapp.presentation.features.settings.AboutSection
import uk.towncrierapp.presentation.features.settings.AppearanceSection
import uk.towncrierapp.presentation.features.settings.AttributionSection
import uk.towncrierapp.presentation.features.settings.LegalSection
import uk.towncrierapp.presentation.links.rememberLinkReporter

/** The signed-out Settings tab. It shows nothing that belongs to an account. */
@Composable
public fun AnonymousSettingsScreen(
    login: LoginUiState,
    appearance: Appearance,
    appVersion: String,
    onSignInRequested: (AuthScreen) -> Unit,
    onAppearanceSelected: (Appearance) -> Unit,
    onPrivacyPolicyClick: () -> Unit,
    onTermsOfServiceClick: () -> Unit,
    onRateAppClick: () -> Boolean,
    modifier: Modifier = Modifier,
) {
    val snackbarHost = remember { SnackbarHostState() }
    val report = rememberLinkReporter(snackbarHost)
    Surface(modifier = modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        Box {
            Column(modifier = Modifier.statusBarsPadding().contentWidth().verticalScroll(rememberScrollState())) {
                Masthead(title = stringResource(R.string.settings_title))
                Column(
                    modifier = Modifier.padding(TownCrierSpacing.md),
                    verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.lg),
                ) {
                    AccountOffer(login, onSignInRequested)
                    AppearanceSection(selected = appearance, onSelected = onAppearanceSelected)
                    AttributionSection()
                    LegalSection(
                        onPrivacyPolicyClick = onPrivacyPolicyClick,
                        onTermsOfServiceClick = onTermsOfServiceClick,
                    )
                    AboutSection(appVersion = appVersion, onRateAppClick = { report(onRateAppClick()) })
                }
            }
            SnackbarHost(snackbarHost, modifier = Modifier.align(Alignment.BottomCenter))
        }
    }
}

@Composable
private fun AccountOffer(
    login: LoginUiState,
    onSignInRequested: (AuthScreen) -> Unit,
) {
    Column(verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
        SectionHeader(stringResource(R.string.settings_account_header))
        SignInControls(
            login = login,
            primaryText = stringResource(R.string.anonymous_create_account_button),
            onPrimaryClick = { onSignInRequested(AuthScreen.SignUp) },
            secondaryText = stringResource(R.string.anonymous_sign_in_button),
            onSecondaryClick = { onSignInRequested(AuthScreen.LogIn) },
        )
        Text(
            text = stringResource(R.string.anonymous_settings_account_footer),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Preview(name = "200% font", fontScale = 2f, widthDp = 360, heightDp = 640)
@Composable
private fun AnonymousSettingsScreenPreview() {
    TownCrierTheme {
        AnonymousSettingsScreen(
            login = LoginUiState(),
            appearance = Appearance.System,
            appVersion = "1.0.0 (1)",
            onSignInRequested = {},
            onAppearanceSelected = {},
            onPrivacyPolicyClick = {},
            onTermsOfServiceClick = {},
            onRateAppClick = { true },
        )
    }
}
