// The routes are named for their screens, not for the file.
@file:Suppress("MatchingDeclarationName")

package uk.towncrierapp.app

import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.exclude
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBars
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.material.icons.filled.Map
import androidx.compose.material.icons.filled.Place
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.Scaffold
import androidx.compose.material3.ScaffoldDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.createSavedStateHandle
import androidx.lifecycle.viewmodel.compose.LocalViewModelStoreOwner
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.NavBackStackEntry
import androidx.navigation.NavGraphBuilder
import androidx.navigation.NavHostController
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import androidx.navigation.toRoute
import kotlinx.coroutines.flow.map
import kotlinx.coroutines.launch
import kotlinx.serialization.Serializable
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.auth.AuthScreen
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.legal.LegalDocumentType
import uk.towncrierapp.presentation.features.LeaveGuard
import uk.towncrierapp.presentation.features.OnScreenAppear
import uk.towncrierapp.presentation.features.RouteEntity
import uk.towncrierapp.presentation.features.RouteEntityViewModel
import uk.towncrierapp.presentation.features.anonymous.AnonymousAccountFooter
import uk.towncrierapp.presentation.features.anonymous.AnonymousApplicationListRoute
import uk.towncrierapp.presentation.features.anonymous.AnonymousApplicationListViewModel
import uk.towncrierapp.presentation.features.anonymous.AnonymousMapRoute
import uk.towncrierapp.presentation.features.anonymous.AnonymousMapViewModel
import uk.towncrierapp.presentation.features.anonymous.AnonymousPostcodeRoute
import uk.towncrierapp.presentation.features.anonymous.AnonymousPostcodeViewModel
import uk.towncrierapp.presentation.features.anonymous.AnonymousSettingsScreen
import uk.towncrierapp.presentation.features.anonymous.AnonymousZoneEditorRoute
import uk.towncrierapp.presentation.features.anonymous.AnonymousZoneEditorViewModel
import uk.towncrierapp.presentation.features.anonymous.AnonymousZonesRoute
import uk.towncrierapp.presentation.features.anonymous.WelcomeScreen
import uk.towncrierapp.presentation.features.applicationdetail.ApplicationDetailRoute
import uk.towncrierapp.presentation.features.applicationdetail.ApplicationDetailViewModel
import uk.towncrierapp.presentation.features.legal.LegalDocumentRoute
import uk.towncrierapp.presentation.features.legal.LegalDocumentViewModel
import uk.towncrierapp.presentation.features.login.LoginUiState
import uk.towncrierapp.presentation.links.openExternalLink
import uk.towncrierapp.presentation.session.AccountEntities
import uk.towncrierapp.presentation.R as PresentationR

@Serializable
private data object Welcome

@Serializable
private data object PostcodeEntry

@Serializable
private data object AnonymousApplications

@Serializable
private data object AnonymousMap

@Serializable
private data object AnonymousZones

@Serializable
private data object AnonymousSettings

@Serializable
private data object AnonymousZoneEditor

/** [documentType] is a [LegalDocumentType] name. */
@Serializable
private data class AnonymousLegal(
    val documentType: String,
)

@Serializable
private data class AnonymousDetail(
    val authority: String,
    val name: String,
    val authoritySlug: String? = null,
)

private val anonymousTabs =
    listOf(
        Tab(AnonymousApplications, PresentationR.string.bottom_nav_applications, Icons.AutoMirrored.Filled.List),
        Tab(AnonymousMap, PresentationR.string.bottom_nav_map, Icons.Filled.Map),
        Tab(AnonymousZones, PresentationR.string.bottom_nav_zones, Icons.Filled.Place),
        Tab(AnonymousSettings, PresentationR.string.settings_title, Icons.Filled.Settings),
    )

private enum class StoredArea { Reading, Absent, Present }

/**
 * Everything a signed-out user sees: the tabs around the stored area or else the way to choose one, and share
 * links. Its ViewModels live until sign-in.
 */
@Composable
internal fun AnonymousContent(
    appGraph: AppGraph,
    login: LoginUiState,
    onSignInRequested: (AuthScreen) -> Unit,
) {
    val areas = appGraph.anonymous.areaRepository
    val storedArea =
        remember(areas) { areas.area.map { if (it == null) StoredArea.Absent else StoredArea.Present } }
    val area by storedArea.collectAsStateWithLifecycle(initialValue = StoredArea.Reading)
    CompositionLocalProvider(LocalViewModelStoreOwner provides appGraph.sessionController.signedOutViewModels) {
        val navController = rememberNavController()
        NavHost(navController = navController, startDestination = SignedOutScreens) {
            composable<SignedOutScreens> {
                when (area) {
                    StoredArea.Reading -> LoadingScreen()
                    StoredArea.Absent -> EntryScreens(appGraph, login, onSignInRequested)
                    StoredArea.Present -> AnonymousShell(appGraph, login, onSignInRequested)
                }
            }
            composable<SharedApplication> { entry ->
                SharedApplicationScreen(
                    route = entry.toRoute<SharedApplication>(),
                    appGraph = appGraph,
                    onClose = { navController.popBackStack<SharedApplication>(inclusive = true) },
                    footer = { AnonymousAccountFooter(login, onSignInRequested) },
                )
            }
        }
        SharedLinkDispatcher(appGraph, navController)
    }
}

@Composable
private fun EntryScreens(
    appGraph: AppGraph,
    login: LoginUiState,
    onSignInRequested: (AuthScreen) -> Unit,
) {
    val navController = rememberNavController()
    NavHost(navController = navController, startDestination = Welcome) {
        composable<Welcome> {
            val coordinator = appGraph.settings.appearanceCoordinator
            val appearance by coordinator.appearance.collectAsStateWithLifecycle()
            val scope = rememberCoroutineScope()
            WelcomeScreen(
                login = login,
                appearance = appearance,
                onAppearanceSelected = { scope.launch { coordinator.setAppearance(it) } },
                onGetStartedClick = { navController.navigate(PostcodeEntry) { launchSingleTop = true } },
                onSignInClick = { onSignInRequested(AuthScreen.LogIn) },
            )
        }
        composable<PostcodeEntry> {
            val entryViewModel: AnonymousPostcodeViewModel =
                viewModel(
                    factory =
                        viewModelFactory {
                            initializer {
                                AnonymousPostcodeViewModel(
                                    appGraph.anonymous.geocoder,
                                    appGraph.anonymous.areaRepository,
                                    createSavedStateHandle(),
                                )
                            }
                        },
                )
            AnonymousPostcodeRoute(viewModel = entryViewModel, onBack = navController::popBackStack)
        }
    }
}

@Composable
private fun AnonymousShell(
    appGraph: AppGraph,
    login: LoginUiState,
    onSignInRequested: (AuthScreen) -> Unit,
) {
    val navController = rememberNavController()
    val backStackEntry by navController.currentBackStackEntryAsState()
    val entities: AccountEntities =
        viewModel(factory = viewModelFactory { initializer { AccountEntities() } })
    val leaveGuard = remember { LeaveGuard() }
    val openApplication = { application: PlanningApplication ->
        navController.open(entities, application)
    }

    Scaffold(
        // Each screen insets itself below the status bar, so that the map can run underneath it.
        contentWindowInsets = ScaffoldDefaults.contentWindowInsets.exclude(WindowInsets.statusBars),
        bottomBar = { BottomBar(anonymousTabs, backStackEntry, navController, leaveGuard) },
    ) { contentPadding ->
        NavHost(
            navController = navController,
            startDestination = AnonymousApplications,
            modifier = Modifier.padding(contentPadding).consumeWindowInsets(contentPadding),
        ) {
            browseScreens(appGraph, login, onSignInRequested, openApplication)
            zoneScreens(appGraph, login, onSignInRequested, navController)
            settingsScreens(appGraph, login, onSignInRequested, navController)
            composable<AnonymousDetail> { entry ->
                Detail(entry, appGraph, entities, navController) {
                    AnonymousAccountFooter(login, onSignInRequested)
                }
            }
        }
    }
}

private fun NavGraphBuilder.browseScreens(
    appGraph: AppGraph,
    login: LoginUiState,
    onSignInRequested: (AuthScreen) -> Unit,
    openApplication: (PlanningApplication) -> Unit,
) {
    composable<AnonymousApplications> {
        val listViewModel: AnonymousApplicationListViewModel =
            viewModel(
                factory =
                    viewModelFactory {
                        initializer {
                            AnonymousApplicationListViewModel(
                                appGraph.anonymous.applicationRepository,
                                appGraph.anonymous.areaRepository,
                            )
                        }
                    },
            )
        OnScreenAppear(listViewModel::load)
        AnonymousApplicationListRoute(listViewModel, login, onSignInRequested, openApplication)
    }
    composable<AnonymousMap> {
        val mapViewModel: AnonymousMapViewModel =
            viewModel(
                factory =
                    viewModelFactory {
                        initializer {
                            AnonymousMapViewModel(
                                appGraph.anonymous.applicationRepository,
                                appGraph.anonymous.areaRepository,
                            )
                        }
                    },
            )
        OnScreenAppear(mapViewModel::load)
        AnonymousMapRoute(mapViewModel, login, onSignInRequested, openApplication)
    }
}

private fun NavGraphBuilder.zoneScreens(
    appGraph: AppGraph,
    login: LoginUiState,
    onSignInRequested: (AuthScreen) -> Unit,
    navController: NavHostController,
) {
    composable<AnonymousZones> {
        val area by appGraph.anonymous.areaRepository.area
            .collectAsStateWithLifecycle(initialValue = null)
        AnonymousZonesRoute(
            area = area,
            login = login,
            onSignInRequested = onSignInRequested,
            onEditArea = { navController.navigate(AnonymousZoneEditor) { launchSingleTop = true } },
        )
    }
    composable<AnonymousZoneEditor> {
        val editorViewModel: AnonymousZoneEditorViewModel =
            viewModel(
                factory =
                    viewModelFactory {
                        initializer {
                            AnonymousZoneEditorViewModel(
                                appGraph.anonymous.geocoder,
                                appGraph.anonymous.areaRepository,
                                createSavedStateHandle(),
                            )
                        }
                    },
            )
        // Popping the editor by name makes a second tap on Cancel harmless.
        AnonymousZoneEditorRoute(
            viewModel = editorViewModel,
            onClose = { navController.popBackStack<AnonymousZoneEditor>(inclusive = true) },
        )
    }
}

private fun NavGraphBuilder.settingsScreens(
    appGraph: AppGraph,
    login: LoginUiState,
    onSignInRequested: (AuthScreen) -> Unit,
    navController: NavHostController,
) {
    composable<AnonymousSettings> {
        val coordinator = appGraph.settings.appearanceCoordinator
        val appearance by coordinator.appearance.collectAsStateWithLifecycle()
        val scope = rememberCoroutineScope()
        val context = LocalContext.current
        val openDocument = { type: LegalDocumentType ->
            navController.navigate(AnonymousLegal(type.name)) { launchSingleTop = true }
        }
        AnonymousSettingsScreen(
            login = login,
            appearance = appearance,
            appVersion = appGraph.displayVersion,
            onSignInRequested = onSignInRequested,
            onAppearanceSelected = { scope.launch { coordinator.setAppearance(it) } },
            onPrivacyPolicyClick = { openDocument(LegalDocumentType.PRIVACY_POLICY) },
            onTermsOfServiceClick = { openDocument(LegalDocumentType.TERMS_OF_SERVICE) },
            onRateAppClick = { openStoreListing { url -> context.openExternalLink(url) } },
        )
    }
    composable<AnonymousLegal> { entry ->
        val type = LegalDocumentType.valueOf(entry.toRoute<AnonymousLegal>().documentType)
        val documentViewModel: LegalDocumentViewModel =
            viewModel(
                factory =
                    viewModelFactory { initializer { LegalDocumentViewModel(appGraph.legal.repository, type) } },
            )
        LegalDocumentRoute(viewModel = documentViewModel, onBack = navController::popBackStack)
    }
}

private fun NavHostController.open(
    entities: AccountEntities,
    application: PlanningApplication,
) {
    entities.remember(application)
    navigate(AnonymousDetail(application.id.authority, application.id.name, application.authority.slug))
}

@Composable
private fun Detail(
    entry: NavBackStackEntry,
    appGraph: AppGraph,
    entities: AccountEntities,
    navController: NavHostController,
    footer: @Composable () -> Unit,
) {
    val route = entry.toRoute<AnonymousDetail>()
    val repository = appGraph.anonymous.applicationRepository
    val applicationViewModel =
        viewModel {
            RouteEntityViewModel(entities.application(PlanningApplicationId(route.authority, route.name))) {
                repository.bySlug(route.authoritySlug ?: throw DomainError.NotFound, route.name)
            }
        }
    RouteEntity(applicationViewModel, onBack = navController::popBackStack) { application ->
        val detailViewModel: ApplicationDetailViewModel =
            viewModel(
                factory =
                    viewModelFactory {
                        initializer { ApplicationDetailViewModel.anonymous(repository, application) }
                    },
            )
        val context = LocalContext.current
        ApplicationDetailRoute(
            viewModel = detailViewModel,
            onBack = navController::popBackStack,
            onShare = { url -> openShareSheet(context, url) },
            footer = footer,
        )
    }
}
