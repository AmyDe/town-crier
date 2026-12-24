// The routes are named for their screens, not for the file.
@file:Suppress("MatchingDeclarationName")

package uk.towncrierapp.app

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.NavBackStackEntry
import androidx.navigation.NavGraphBuilder
import androidx.navigation.NavHostController
import androidx.navigation.compose.composable
import androidx.navigation.toRoute
import kotlinx.serialization.Serializable
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.domain.watchzones.WatchZoneRepository
import uk.towncrierapp.presentation.features.OnScreenAppear
import uk.towncrierapp.presentation.features.RouteEntity
import uk.towncrierapp.presentation.features.RouteEntityViewModel
import uk.towncrierapp.presentation.features.watchzones.WatchZoneEditorRoute
import uk.towncrierapp.presentation.features.watchzones.WatchZoneEditorViewModel
import uk.towncrierapp.presentation.features.watchzones.WatchZoneListViewModel
import uk.towncrierapp.presentation.features.watchzones.WatchZonesRoute

@Serializable
internal data object WatchZones

/** The watch-zone editor destination. A null [zoneId] means "create". */
@Serializable
internal data class WatchZoneEditorDestination(
    val zoneId: String? = null,
)

internal fun NavGraphBuilder.watchZonesNavGraph(shell: Shell) {
    composable<WatchZones> { WatchZonesTab(shell) }
    composable<WatchZoneEditorDestination> { entry -> WatchZoneEditorContent(entry, shell) }
}

internal fun watchZoneEditorDestinationFor(zone: WatchZone) = WatchZoneEditorDestination(zoneId = zone.id.value)

// There is no endpoint for one zone, so the list is the source.
internal suspend fun WatchZoneRepository.zone(id: WatchZoneId): WatchZone =
    zones().firstOrNull { it.id == id } ?: throw DomainError.Unexpected("Watch zone not found")

@Composable
private fun WatchZonesTab(shell: Shell) {
    val listViewModel: WatchZoneListViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer {
                        WatchZoneListViewModel(
                            shell.appGraph.watchZones.repository,
                            shell.tier,
                            shell.appGraph.watchZones.workTagCatalog,
                        )
                    }
                },
        )
    OnScreenAppear(listViewModel::load)
    WatchZonesRoute(
        viewModel = listViewModel,
        onZoneSelected = { zone ->
            shell.entities.remember(zone)
            shell.navController.navigate(watchZoneEditorDestinationFor(zone))
        },
        onAddZone = { shell.navController.navigate(WatchZoneEditorDestination()) },
        onSettingsClick = shell::openSettings,
    )
}

/** Save-403 and dismiss-on-save are state the ViewModel exposes; see `WatchZoneEditorRoute`. */
@Composable
private fun WatchZoneEditorContent(
    entry: NavBackStackEntry,
    shell: Shell,
) {
    val zoneId = entry.toRoute<WatchZoneEditorDestination>().zoneId?.let(::WatchZoneId)
    if (zoneId == null) {
        WatchZoneEditor(shell, editingZone = null)
    } else {
        val zoneViewModel =
            viewModel {
                RouteEntityViewModel(shell.entities.zone(zoneId)) {
                    shell.appGraph.watchZones.repository
                        .zone(zoneId)
                }
            }
        RouteEntity(zoneViewModel, onBack = shell.navController::popBackStack) { zone ->
            WatchZoneEditor(shell, editingZone = zone)
        }
    }
}

@Composable
private fun WatchZoneEditor(
    shell: Shell,
    editingZone: WatchZone?,
) {
    val navController = shell.navController
    val editorViewModel: WatchZoneEditorViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer {
                        WatchZoneEditorViewModel(
                            shell.appGraph.watchZones.postcodeGeocoder,
                            shell.appGraph.watchZones.repository,
                            shell.tier,
                            editingZone,
                            shell.appGraph.watchZones.workTagCatalog,
                        )
                    }
                },
        )
    WatchZoneEditorRoute(
        viewModel = editorViewModel,
        leaveGuard = shell.leaveGuard,
        onSaveSuccess = { navController.popBackStack() },
        onDismiss = navController::popBackStack,
        // No paywall destination yet: dismiss the editor.
        onUpgradeRequired = {
            // Hitting a limit is no moment to ask for a review.
            shell.appGraph.reviewPrompt.tracker
                .suppressThisSession()
            navController.popBackStack()
        },
    )
}
