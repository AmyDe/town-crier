// The route is named for its screen, not for the file.
@file:Suppress("MatchingDeclarationName")

package uk.towncrierapp.app

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import kotlinx.serialization.Serializable
import uk.towncrierapp.domain.legal.LegalDocumentType
import uk.towncrierapp.presentation.features.settings.DataExportViewModel
import uk.towncrierapp.presentation.features.settings.SettingsPlanSource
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
                            plan = SettingsPlanSource(shell.tier, shell.session.coordinator.purchases),
                            appVersion = graph.displayVersion,
                            signOutSupport =
                                SettingsSignOutSupport(
                                    pushRegistration = graph.push.registration,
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
    ReloadAfterPlans(shell, settingsViewModel)
    SettingsRoute(
        viewModel = settingsViewModel,
        exportViewModel = exportViewModel,
        onBack = navController::popBackStack,
        onViewPlansClick = shell.session::openPaywall,
        onNotificationPreferencesClick = { navController.navigate(NotificationPreferencesDestination) },
        onWebhooksClick = { navController.navigate(WebhooksDestination) },
        onPrivacyPolicyClick = { navController.openLegalDocument(LegalDocumentType.PRIVACY_POLICY) },
        onTermsOfServiceClick = { navController.openLegalDocument(LegalDocumentType.TERMS_OF_SERVICE) },
        onRateAppClick = { openStoreListing { url -> context.openExternalLink(url) } },
    )
}

// The plans cover this screen without leaving it, so it reads what was bought when they close.
@Composable
private fun ReloadAfterPlans(
    shell: Shell,
    settings: SettingsViewModel,
) {
    val isShowing by shell.session.isPaywallOpen.collectAsStateWithLifecycle()
    var wasShowing by remember { mutableStateOf(false) }
    LaunchedEffect(isShowing) {
        if (wasShowing && !isShowing) settings.load()
        wasShowing = isShowing
    }
}
