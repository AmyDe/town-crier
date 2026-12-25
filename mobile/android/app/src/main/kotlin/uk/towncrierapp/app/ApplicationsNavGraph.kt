// The routes are named for their screens, not for the file.
@file:Suppress("MatchingDeclarationName")

package uk.towncrierapp.app

import androidx.compose.runtime.Composable
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.NavBackStackEntry
import androidx.navigation.NavGraphBuilder
import androidx.navigation.NavHostController
import androidx.navigation.compose.composable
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
import uk.towncrierapp.presentation.features.pushnudge.PushNudgeRoute
import uk.towncrierapp.presentation.features.pushnudge.PushNudgeViewModel
import uk.towncrierapp.presentation.session.AccountEntities

@Serializable
internal data object Applications

@Serializable
internal data class ApplicationDetailDestination(
    val authority: String,
    val name: String,
)

internal fun NavGraphBuilder.applicationsNavGraph(shell: Shell) {
    composable<Applications> { ApplicationsTab(shell) }
    composable<ApplicationDetailDestination> { entry -> ApplicationDetail(entry, shell) }
}

internal fun NavHostController.openApplication(
    entities: AccountEntities,
    application: PlanningApplication,
    justRead: Boolean = false,
) {
    entities.remember(application, justRead)
    navigate(ApplicationDetailDestination(authority = application.id.authority, name = application.id.name))
}

@Composable
private fun ApplicationsTab(shell: Shell) {
    val graph = shell.appGraph
    val listViewModel: ApplicationListViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer {
                        ApplicationListViewModel(
                            graph.applications.repository,
                            graph.watchZones.repository,
                            graph.applications.notificationStateRepository,
                            graph.applications.listPreferencesStore,
                        )
                    }
                },
        )
    val nudgeViewModel: PushNudgeViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer {
                        PushNudgeViewModel(graph.settings.notificationPermission, shell.tier, graph.push.isAvailable)
                    }
                },
        )
    OnScreenAppear(listViewModel::load)
    ApplicationListRoute(
        viewModel = listViewModel,
        onApplicationSelected = { application ->
            shell.navController.openApplication(shell.entities, application)
        },
        onAddZoneClick = { shell.navController.navigate(WatchZoneEditorDestination()) },
        onSettingsClick = shell::openSettings,
        banner = { PushNudgeRoute(nudgeViewModel) },
    )
}

@Composable
private fun ApplicationDetail(
    entry: NavBackStackEntry,
    shell: Shell,
) {
    val graph = shell.appGraph
    val navController = shell.navController
    val route = entry.toRoute<ApplicationDetailDestination>()
    val applicationViewModel =
        viewModel {
            RouteEntityViewModel(shell.entities.application(PlanningApplicationId(route.authority, route.name))) {
                graph.applications.repository.detail(route.authority, route.name)
            }
        }
    RouteEntity(applicationViewModel, onBack = navController::popBackStack) { application ->
        val detailViewModel: ApplicationDetailViewModel =
            viewModel(
                factory =
                    viewModelFactory {
                        initializer {
                            ApplicationDetailViewModel(
                                graph.applications.repository,
                                graph.saved.repository,
                                application,
                                isCurrent = shell.entities.takeJustRead(application.id),
                                onSaved = {
                                    graph.reviewPrompt.tracker.recordSignal(ReviewSignal.SavedApplication)
                                },
                                onPortalOpened = {
                                    graph.reviewPrompt.tracker.recordSignal(ReviewSignal.TappedPortal)
                                },
                            )
                        }
                    },
            )
        val context = LocalContext.current
        ApplicationDetailRoute(
            viewModel = detailViewModel,
            onBack = navController::popBackStack,
            onShare = { url -> openShareSheet(context, url) },
        )
    }
}
