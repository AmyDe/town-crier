// The route is named for its screen, not for the file.
@file:Suppress("MatchingDeclarationName")

package uk.towncrierapp.app

import androidx.compose.runtime.Composable
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import kotlinx.serialization.Serializable
import uk.towncrierapp.domain.legal.LegalDocumentType
import uk.towncrierapp.presentation.features.settings.DataExportViewModel
import uk.towncrierapp.presentation.features.settings.SettingsRoute
import uk.towncrierapp.presentation.features.settings.SettingsSignOutSupport
import uk.towncrierapp.presentation.features.settings.SettingsViewModel
import uk.towncrierapp.presentation.features.settings.exportWriter
import uk.towncrierapp.presentation.links.openExternalLink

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
                            appVersion = graph.displayVersion,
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
    val exportViewModel: DataExportViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer {
                        DataExportViewModel(graph.userProfileRepository, exportWriter(graph.settings.cacheDir))
                    }
                },
        )
    SettingsRoute(
        viewModel = settingsViewModel,
        exportViewModel = exportViewModel,
        onBack = navController::popBackStack,
        onNotificationPreferencesClick = { navController.navigate(NotificationPreferencesDestination) },
        onWebhooksClick = { navController.navigate(WebhooksDestination) },
        onPrivacyPolicyClick = { navController.openLegalDocument(LegalDocumentType.PRIVACY_POLICY) },
        onTermsOfServiceClick = { navController.openLegalDocument(LegalDocumentType.TERMS_OF_SERVICE) },
        onRateAppClick = { openStoreListing { url -> context.openExternalLink(url) } },
    )
}
