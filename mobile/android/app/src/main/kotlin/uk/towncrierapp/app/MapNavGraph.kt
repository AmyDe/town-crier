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
import uk.towncrierapp.presentation.features.map.MapRoute
import uk.towncrierapp.presentation.features.map.MapViewModel

@Serializable
internal data object MapDestination

internal fun NavGraphBuilder.mapNavGraph(shell: Shell) {
    composable<MapDestination> { MapTab(shell) }
}

@Composable
private fun MapTab(shell: Shell) {
    val graph = shell.appGraph
    val mapViewModel: MapViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer {
                        MapViewModel(
                            graph.applications.repository,
                            graph.watchZones.repository,
                            graph.saved.repository,
                            graph.map.preferencesStore,
                        )
                    }
                },
        )
    OnScreenAppear(mapViewModel::load)
    MapRoute(
        viewModel = mapViewModel,
        onSettingsClick = shell::openSettings,
        onViewFullDetails = { application -> shell.navController.openApplication(shell.entities, application) },
    )
}
