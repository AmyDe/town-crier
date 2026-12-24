// The route is named for its screen, not for the file.
@file:Suppress("MatchingDeclarationName")

package uk.towncrierapp.app

import androidx.compose.runtime.Composable
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import uk.towncrierapp.domain.legal.LegalDocumentType
import uk.towncrierapp.presentation.features.settings.SettingsRoute
import uk.towncrierapp.presentation.features.settings.SettingsSignOutSupport
import uk.towncrierapp.presentation.features.settings.SettingsViewModel

/** The Settings screen, opened from the settings icon on every tab. */
@Serializable
internal data object SettingsDestination

internal fun NavGraphBuilder.settingsNavGraph(shell: Shell) {
    composable<SettingsDestination> { SettingsContent(shell) }
}

@Composable
private fun SettingsContent(shell: Shell) {
    val graph = shell.appGraph
    val navController = shell.navController
    val context = LocalContext.current
    val coroutineScope = rememberCoroutineScope()
    val settingsViewModel: SettingsViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer {
                        SettingsViewModel(
                            authenticationService = graph.authenticationService,
                            userProfileRepository = graph.userProfileRepository,
                            appearanceCoordinator = graph.settings.appearanceCoordinator,
                            tier = shell.tier,
                            appVersion = graph.currentVersion,
                            signOutSupport =
                                SettingsSignOutSupport(
                                    deviceTokenRepository = graph.push.deviceTokenRepository,
                                    onSigningOut = { graph.sessionController.signingOut(shell.account) },
                                    onSignOutFailed = { graph.sessionController.signOutFailed(shell.account) },
                                    onSignedOut = { graph.sessionController.signedOut(shell.account) },
                                ),
                        )
                    }
                },
        )
    SettingsRoute(
        viewModel = settingsViewModel,
        onBack = navController::popBackStack,
        onNotificationPreferencesClick = { navController.navigate(NotificationPreferencesDestination) },
        onWebhooksClick = { navController.navigate(WebhooksDestination) },
        onPrivacyPolicyClick = { navController.openLegalDocument(LegalDocumentType.PRIVACY_POLICY) },
        onTermsOfServiceClick = { navController.openLegalDocument(LegalDocumentType.TERMS_OF_SERVICE) },
        onRateAppClick = {
            coroutineScope.launch { requestReviewOrOpenStoreListing(context, graph.activityProvider) }
        },
    )
}
