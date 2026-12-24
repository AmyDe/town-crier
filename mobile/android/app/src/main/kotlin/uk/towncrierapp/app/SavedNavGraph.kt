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
import uk.towncrierapp.presentation.features.saved.SavedListRoute
import uk.towncrierapp.presentation.features.saved.SavedListViewModel

@Serializable
internal data object Saved

internal fun NavGraphBuilder.savedNavGraph(shell: Shell) {
    composable<Saved> { SavedTab(shell) }
}

@Composable
private fun SavedTab(shell: Shell) {
    val savedViewModel: SavedListViewModel =
        viewModel(
            factory = viewModelFactory { initializer { SavedListViewModel(shell.appGraph.saved.repository) } },
        )
    OnScreenAppear(savedViewModel::load)
    SavedListRoute(
        viewModel = savedViewModel,
        onApplicationSelected = { application ->
            shell.navController.openApplication(shell.entities, application)
        },
        onSettingsClick = shell::openSettings,
    )
}
