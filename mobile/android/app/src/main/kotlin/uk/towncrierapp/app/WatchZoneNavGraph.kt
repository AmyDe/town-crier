package uk.towncrierapp.app

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.NavBackStackEntry
import androidx.navigation.NavHostController
import androidx.navigation.toRoute
import kotlinx.coroutines.flow.StateFlow
import kotlinx.serialization.Serializable
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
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
import uk.towncrierapp.presentation.features.watchzones.ZonePreferencesRoute
import uk.towncrierapp.presentation.features.watchzones.ZonePreferencesViewModel
import uk.towncrierapp.presentation.session.AccountEntities

/** The watch-zone editor destination. A null [zoneId] means "create". */
@Serializable
internal data class WatchZoneEditorDestination(
    val zoneId: String? = null,
)

/** The per-zone notification-preferences destination, reached from a watch-zone row. */
@Serializable
internal data class ZonePreferencesDestination(
    val zoneId: String,
    val zoneName: String,
)

internal fun watchZoneEditorDestinationFor(zone: WatchZone) = WatchZoneEditorDestination(zoneId = zone.id.value)

// There is no endpoint for one zone, so the list is the source.
internal suspend fun WatchZoneRepository.zone(id: WatchZoneId): WatchZone =
    zones().firstOrNull { it.id == id } ?: throw DomainError.Unexpected("Watch zone not found")

@Composable
internal fun WatchZonesTab(
    appGraph: AppGraph,
    tier: StateFlow<SubscriptionTier>,
    navController: NavHostController,
    onSettingsClick: () -> Unit,
    entities: AccountEntities,
) {
    val listViewModel: WatchZoneListViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer { WatchZoneListViewModel(appGraph.watchZoneRepository, tier) }
                },
        )
    OnScreenAppear(listViewModel::load)
    WatchZonesRoute(
        viewModel = listViewModel,
        onZoneSelected = { zone ->
            entities.remember(zone)
            navController.navigate(watchZoneEditorDestinationFor(zone))
        },
        onZonePreferencesSelected = { zone ->
            navController.navigate(ZonePreferencesDestination(zoneId = zone.id.value, zoneName = zone.name))
        },
        onAddZone = { navController.navigate(WatchZoneEditorDestination()) },
        onSettingsClick = onSettingsClick,
    )
}

/** Create/edit a watch zone. Save-403 / dismiss-on-save routing is state the ViewModel exposes; see `WatchZoneEditorRoute`. */
@Composable
internal fun WatchZoneEditorDestinationContent(
    entry: NavBackStackEntry,
    appGraph: AppGraph,
    tier: StateFlow<SubscriptionTier>,
    navController: NavHostController,
    entities: AccountEntities,
) {
    val zoneId = entry.toRoute<WatchZoneEditorDestination>().zoneId?.let(::WatchZoneId)
    if (zoneId == null) {
        WatchZoneEditor(appGraph, tier, navController, editingZone = null)
    } else {
        val zoneViewModel =
            viewModel {
                RouteEntityViewModel(entities.zone(zoneId)) { appGraph.watchZoneRepository.zone(zoneId) }
            }
        RouteEntity(zoneViewModel, onBack = navController::popBackStack) { zone ->
            WatchZoneEditor(appGraph, tier, navController, editingZone = zone)
        }
    }
}

@Composable
private fun WatchZoneEditor(
    appGraph: AppGraph,
    tier: StateFlow<SubscriptionTier>,
    navController: NavHostController,
    editingZone: WatchZone?,
) {
    val editorViewModel: WatchZoneEditorViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer {
                        WatchZoneEditorViewModel(
                            appGraph.postcodeGeocoder,
                            appGraph.watchZoneRepository,
                            tier,
                            editingZone,
                            appGraph.applicationCacheStore,
                        )
                    }
                },
        )
    WatchZoneEditorRoute(
        viewModel = editorViewModel,
        onSaveSuccess = { navController.popBackStack() },
        onDismiss = navController::popBackStack,
        // No paywall destination yet: dismiss the editor.
        onUpgradeRequired = { navController.popBackStack() },
    )
}

/** Per-zone notification preferences, reached from a watch-zone row. */
@Composable
internal fun ZonePreferencesDestinationContent(
    entry: NavBackStackEntry,
    appGraph: AppGraph,
    tier: StateFlow<SubscriptionTier>,
    navController: NavHostController,
) {
    val route = entry.toRoute<ZonePreferencesDestination>()
    val preferencesViewModel: ZonePreferencesViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer {
                        ZonePreferencesViewModel(
                            appGraph.zonePreferencesRepository,
                            WatchZoneId(route.zoneId),
                            route.zoneName,
                            tier,
                        )
                    }
                },
        )
    ZonePreferencesRoute(viewModel = preferencesViewModel, onDismiss = navController::popBackStack)
}
