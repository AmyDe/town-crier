// Groups every applications-browsing nav destination, so the file is not named
// after any single declaration.
@file:Suppress("MatchingDeclarationName")

package uk.towncrierapp.app

import androidx.compose.runtime.Composable
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.NavBackStackEntry
import androidx.navigation.NavHostController
import androidx.navigation.toRoute
import kotlinx.serialization.Serializable
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.reviewprompt.ReviewSignal
import uk.towncrierapp.presentation.features.OnScreenAppear
import uk.towncrierapp.presentation.features.RouteEntity
import uk.towncrierapp.presentation.features.RouteEntityViewModel
import uk.towncrierapp.presentation.features.applicationdetail.ApplicationDetailRoute
import uk.towncrierapp.presentation.features.applicationdetail.ApplicationDetailViewModel
import uk.towncrierapp.presentation.features.applicationlist.ApplicationListRoute
import uk.towncrierapp.presentation.features.applicationlist.ApplicationListViewModel
import uk.towncrierapp.presentation.features.saved.SavedListRoute
import uk.towncrierapp.presentation.features.saved.SavedListViewModel
import uk.towncrierapp.presentation.session.AccountEntities

@Serializable
internal data class ApplicationDetailDestination(
    val authority: String,
    val name: String,
)

internal fun NavHostController.openApplication(
    entities: AccountEntities,
    application: PlanningApplication,
) {
    entities.remember(application)
    navigate(ApplicationDetailDestination(authority = application.id.authority, name = application.id.name))
}

@Composable
internal fun ApplicationsTab(
    appGraph: AppGraph,
    navController: NavHostController,
    onSettingsClick: () -> Unit,
    entities: AccountEntities,
) {
    val listViewModel: ApplicationListViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer {
                        ApplicationListViewModel(
                            appGraph.planningApplicationRepository,
                            appGraph.watchZoneRepository,
                            appGraph.notificationStateRepository,
                            appGraph.applicationCacheStore,
                            appGraph.applicationListPreferencesStore,
                        )
                    }
                },
        )
    OnScreenAppear(listViewModel::load)
    ApplicationListRoute(
        viewModel = listViewModel,
        onApplicationSelected = { application -> navController.openApplication(entities, application) },
        onAddZoneClick = { navController.navigate(WatchZoneEditorDestination()) },
        onSettingsClick = onSettingsClick,
    )
}

@Composable
internal fun SavedTab(
    appGraph: AppGraph,
    navController: NavHostController,
    onSettingsClick: () -> Unit,
    entities: AccountEntities,
) {
    val savedViewModel: SavedListViewModel =
        viewModel(
            factory = viewModelFactory { initializer { SavedListViewModel(appGraph.savedApplicationRepository) } },
        )
    OnScreenAppear(savedViewModel::load)
    SavedListRoute(
        viewModel = savedViewModel,
        onApplicationSelected = { application -> navController.openApplication(entities, application) },
        onSettingsClick = onSettingsClick,
    )
}

@Composable
internal fun ApplicationDetailDestinationContent(
    entry: NavBackStackEntry,
    appGraph: AppGraph,
    navController: NavHostController,
    entities: AccountEntities,
) {
    val route = entry.toRoute<ApplicationDetailDestination>()
    val applicationViewModel =
        viewModel {
            RouteEntityViewModel(entities.application(PlanningApplicationId(route.authority, route.name))) {
                appGraph.planningApplicationRepository.detail(route.authority, route.name)
            }
        }
    RouteEntity(applicationViewModel, onBack = navController::popBackStack) { application ->
        val detailViewModel: ApplicationDetailViewModel =
            viewModel(
                factory =
                    viewModelFactory {
                        initializer {
                            ApplicationDetailViewModel(
                                appGraph.planningApplicationRepository,
                                appGraph.savedApplicationRepository,
                                application,
                                onSaved = {
                                    appGraph.reviewPromptTracker.recordSignal(ReviewSignal.SavedApplication)
                                },
                            )
                        }
                    },
            )
        ApplicationDetailRoute(viewModel = detailViewModel, onBack = navController::popBackStack)
    }
}
