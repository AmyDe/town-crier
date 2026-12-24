// The route is named for its screen, not for the file.
@file:Suppress("MatchingDeclarationName")

package uk.towncrierapp.app

import androidx.compose.runtime.Composable
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import kotlinx.serialization.Serializable
import uk.towncrierapp.presentation.features.OnScreenAppear
import uk.towncrierapp.presentation.features.notificationprefs.NotificationPreferencesRoute
import uk.towncrierapp.presentation.features.notificationprefs.NotificationPreferencesViewModel

/** The notification preferences, opened from a Settings row. */
@Serializable
internal data object NotificationPreferencesDestination

internal fun NavGraphBuilder.notificationPreferencesNavGraph(shell: Shell) {
    composable<NotificationPreferencesDestination> { NotificationPreferencesContent(shell) }
}

@Composable
private fun NotificationPreferencesContent(shell: Shell) {
    val viewModel: NotificationPreferencesViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer {
                        NotificationPreferencesViewModel(
                            shell.appGraph.userProfileRepository,
                            shell.appGraph.watchZones.repository,
                            shell.appGraph.settings.notificationPermission,
                        ) {
                            shell.appGraph.sessionController.currentSessionToken() === shell.account
                        }
                    }
                },
        )
    OnScreenAppear(viewModel::load)
    NotificationPreferencesRoute(
        viewModel = viewModel,
        onBack = shell.navController::popBackStack,
        onZonesClick = { shell.navController.navigateToTab(WatchZones) },
    )
}
