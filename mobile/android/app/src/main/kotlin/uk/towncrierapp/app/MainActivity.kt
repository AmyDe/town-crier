package uk.towncrierapp.app

import android.content.Intent
import android.net.Uri
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.material.icons.filled.Map
import androidx.compose.material.icons.filled.Place
import androidx.compose.material.icons.filled.Star
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.NavigationBar
import androidx.compose.material3.NavigationBarItem
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.LocalViewModelStoreOwner
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.NavGraphBuilder
import androidx.navigation.NavHostController
import androidx.navigation.compose.NavHost
import androidx.navigation.compose.composable
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import kotlinx.coroutines.flow.StateFlow
import kotlinx.serialization.Serializable
import uk.towncrierapp.domain.reviewprompt.ReviewSignal
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.auth.OnboardingPresentation
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.features.forceupdate.ForceUpdateScreen
import uk.towncrierapp.presentation.features.forceupdate.ForceUpdateViewModel
import uk.towncrierapp.presentation.features.forceupdate.PLAY_STORE_URL
import uk.towncrierapp.presentation.features.login.LoginRoute
import uk.towncrierapp.presentation.features.login.LoginViewModel
import uk.towncrierapp.presentation.session.AccountEntities
import uk.towncrierapp.presentation.session.AccountScope
import uk.towncrierapp.presentation.session.AccountViewModel
import uk.towncrierapp.presentation.session.SessionState
import uk.towncrierapp.presentation.sharing.DeepLinkResolution
import uk.towncrierapp.presentation.sharing.DeepLinkViewModel
import uk.towncrierapp.presentation.sharing.linkToOpen
import uk.towncrierapp.presentation.R as PresentationR

/**
 * Town Crier's single activity. `launchMode="singleTask"` keeps App Link taps routed to this one instance
 * through [onNewIntent].
 */
public class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val appGraph = (application as TownCrierApplication).appGraph
        appGraph.activityHosts.attach(this)
        openAppLink(appGraph, intent, isRecreation = savedInstanceState != null)
        setContent {
            val appearance by appGraph.appearanceCoordinator.appearance.collectAsStateWithLifecycle()
            LaunchedEffect(Unit) { appGraph.appearanceCoordinator.load() }
            TownCrierTheme(appearance = appearance) {
                TownCrierApp(appGraph = appGraph)
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        openAppLink((application as TownCrierApplication).appGraph, intent, isRecreation = false)
    }

    override fun onDestroy() {
        super.onDestroy()
        (application as TownCrierApplication).appGraph.activityHosts.detach(this, isFinishing)
    }
}

private fun openAppLink(
    appGraph: AppGraph,
    intent: Intent,
    isRecreation: Boolean,
) {
    linkToOpen(
        data = intent.dataString,
        isRecreation = isRecreation,
        isFromRecents = intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY != 0,
    )?.let(appGraph.pendingLinkHolder::linkReceived)
}

@Serializable
internal data object Applications

@Serializable
internal data object WatchZones

@Serializable
internal data object Saved

@Serializable
internal data object Map

// A no-arg `@Serializable data object` route's KSerializer serialName is its
// fully qualified class name — comparing against it is a simpler, equally
// reliable way to tell "is this bottom-nav tab currently selected" than the
// generic `NavDestination.hasRoute<T>()` extension.
private val APPLICATIONS_ROUTE = Applications::class.qualifiedName
private val WATCH_ZONES_ROUTE = WatchZones::class.qualifiedName
private val SAVED_ROUTE = Saved::class.qualifiedName
private val MAP_ROUTE = Map::class.qualifiedName

/** Root routing: the force-update gate, then whatever the [SessionState] calls for. */
@Composable
public fun TownCrierApp(appGraph: AppGraph) {
    val sessionController = appGraph.sessionController
    val loginViewModel: LoginViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer { LoginViewModel(appGraph.authenticationService, sessionController::signedIn) }
                },
        )
    val forceUpdateViewModel: ForceUpdateViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer { ForceUpdateViewModel(appGraph.versionConfigService, appGraph.currentVersion) }
                },
        )

    val session by sessionController.state.collectAsStateWithLifecycle()
    val forceUpdateState by forceUpdateViewModel.uiState.collectAsStateWithLifecycle()
    val context = LocalContext.current

    LaunchedEffect(Unit) { sessionController.restore() }
    LaunchedEffect(session is SessionState.SignedIn) { forceUpdateViewModel.checkVersion() }

    Surface(modifier = Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        if (forceUpdateState.requiresUpdate) {
            ForceUpdateScreen(
                onUpdateClick = { context.startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(PLAY_STORE_URL))) },
            )
        } else {
            when (val current = session) {
                SessionState.Restoring -> {
                    LoadingScreen()
                }

                SessionState.SignedOut, SessionState.Expired -> {
                    LoginRoute(viewModel = loginViewModel, sessionExpired = current == SessionState.Expired)
                }

                is SessionState.SignedIn -> {
                    // Keyed so saved UI state, the back stack included, never crosses to another session.
                    key(current.account.key) {
                        AccountContent(appGraph = appGraph, account = current.account)
                    }
                }
            }
        }
    }
}

/** Everything belonging to one account: its ViewModels live in [account], then the onboarding gate and shell. */
@Composable
private fun AccountContent(
    appGraph: AppGraph,
    account: AccountScope,
) {
    CompositionLocalProvider(LocalViewModelStoreOwner provides account) {
        val accountViewModel: AccountViewModel =
            viewModel(
                factory = viewModelFactory { initializer { AccountViewModel(appGraph.newAuthCoordinator()) } },
            )
        val coordinator = accountViewModel.coordinator
        val onboardingPresentation by coordinator.onboardingPresentation.collectAsStateWithLifecycle()
        val navController = rememberNavController()

        when (onboardingPresentation) {
            OnboardingPresentation.Undetermined -> {
                LoadingScreen()
            }

            OnboardingPresentation.Required -> {
                OnboardingGate(
                    appGraph = appGraph,
                    tier = coordinator.subscriptionTier,
                    onOnboardingComplete = coordinator::onOnboardingCompleted,
                )
            }

            OnboardingPresentation.NotRequired -> {
                AuthedShell(
                    appGraph = appGraph,
                    account = account,
                    tier = coordinator.subscriptionTier,
                    navController = navController,
                )
            }
        }
    }
}

/**
 * The signed-in shell: bottom navigation around the NavHost. Each tab's own top app bar carries the settings
 * action, so there is no second bar here.
 */
@Composable
private fun AuthedShell(
    appGraph: AppGraph,
    account: AccountScope,
    tier: StateFlow<SubscriptionTier>,
    navController: NavHostController,
    modifier: Modifier = Modifier,
) {
    val backStackEntry by navController.currentBackStackEntryAsState()
    val currentRoute = backStackEntry?.destination?.route

    val entities: AccountEntities =
        viewModel(viewModelStoreOwner = account, factory = viewModelFactory { initializer { AccountEntities() } })

    DeepLinkDispatcher(appGraph = appGraph, navController = navController, entities = entities)

    Scaffold(
        modifier = modifier,
        bottomBar = { AuthedBottomBar(currentRoute = currentRoute, navController = navController) },
    ) { contentPadding ->
        AuthedNavHost(
            appGraph = appGraph,
            account = account,
            entities = entities,
            tier = tier,
            navController = navController,
            modifier = Modifier.padding(contentPadding),
        )
    }
}

/** Resolves the ready App Link and navigates to it. A link that fails to resolve is dropped. */
@Composable
private fun DeepLinkDispatcher(
    appGraph: AppGraph,
    navController: NavHostController,
    entities: AccountEntities,
) {
    val deepLinkViewModel: DeepLinkViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer {
                        DeepLinkViewModel(
                            appGraph.planningApplicationRepository,
                            onOpenedAlert = { appGraph.reviewPromptTracker.recordSignal(ReviewSignal.OpenedAlert) },
                        )
                    }
                },
        )
    val readyLink by appGraph.pendingLinkHolder.readyLink.collectAsStateWithLifecycle()
    val deepLinkState by deepLinkViewModel.uiState.collectAsStateWithLifecycle()

    LaunchedEffect(readyLink) {
        readyLink?.let {
            deepLinkViewModel.resolve(it)
            appGraph.pendingLinkHolder.consume()
        }
    }

    LaunchedEffect(deepLinkState.resolution) {
        val resolution = deepLinkState.resolution ?: return@LaunchedEffect
        when (resolution) {
            is DeepLinkResolution.ShowApplication -> {
                navController.navigateToTab(Applications)
                navController.openApplication(entities, resolution.application)
            }

            DeepLinkResolution.ShowApplicationsList -> {
                navController.navigateToTab(Applications)
            }
        }
        deepLinkViewModel.consumeResolution()
    }
}

@Composable
private fun AuthedNavHost(
    appGraph: AppGraph,
    account: AccountScope,
    entities: AccountEntities,
    tier: StateFlow<SubscriptionTier>,
    navController: NavHostController,
    modifier: Modifier = Modifier,
) {
    val onSettingsClick: () -> Unit = { navController.navigate(SettingsDestination) }
    NavHost(navController = navController, startDestination = Applications, modifier = modifier) {
        tabDestinations(appGraph, entities, tier, navController, onSettingsClick)
        composable<WatchZoneEditorDestination> { entry ->
            WatchZoneEditorDestinationContent(
                entry = entry,
                appGraph = appGraph,
                tier = tier,
                navController = navController,
                entities = entities,
            )
        }
        composable<ZonePreferencesDestination> { entry ->
            ZonePreferencesDestinationContent(
                entry = entry,
                appGraph = appGraph,
                tier = tier,
                navController = navController,
            )
        }
        composable<ApplicationDetailDestination> { entry ->
            ApplicationDetailDestinationContent(
                entry = entry,
                appGraph = appGraph,
                navController = navController,
                entities = entities,
            )
        }
        composable<SettingsDestination> {
            SettingsDestinationContent(
                appGraph = appGraph,
                tier = tier,
                account = account,
                navController = navController,
            )
        }
        composable<NotificationPreferencesDestination> {
            NotificationPreferencesDestinationContent(appGraph = appGraph, navController = navController)
        }
        composable<LegalDocumentDestination> { entry ->
            LegalDocumentDestinationContent(entry = entry, appGraph = appGraph, navController = navController)
        }
    }
}

private fun NavGraphBuilder.tabDestinations(
    appGraph: AppGraph,
    entities: AccountEntities,
    tier: StateFlow<SubscriptionTier>,
    navController: NavHostController,
    onSettingsClick: () -> Unit,
) {
    composable<Applications> {
        ApplicationsTab(
            appGraph = appGraph,
            navController = navController,
            onSettingsClick = onSettingsClick,
            entities = entities,
        )
    }
    composable<WatchZones> {
        WatchZonesTab(
            appGraph = appGraph,
            tier = tier,
            navController = navController,
            onSettingsClick = onSettingsClick,
            entities = entities,
        )
    }
    composable<Saved> {
        SavedTab(
            appGraph = appGraph,
            navController = navController,
            onSettingsClick = onSettingsClick,
            entities = entities,
        )
    }
    composable<Map> {
        MapTab(
            appGraph = appGraph,
            navController = navController,
            onSettingsClick = onSettingsClick,
            entities = entities,
        )
    }
}

@Composable
private fun AuthedBottomBar(
    currentRoute: String?,
    navController: NavHostController,
) {
    NavigationBar {
        NavigationBarItem(
            selected = currentRoute == APPLICATIONS_ROUTE,
            onClick = { navController.navigateToTab(Applications) },
            icon = { Icon(imageVector = Icons.AutoMirrored.Filled.List, contentDescription = null) },
            label = { Text(stringResource(PresentationR.string.bottom_nav_applications)) },
        )
        NavigationBarItem(
            selected = currentRoute == WATCH_ZONES_ROUTE,
            onClick = { navController.navigateToTab(WatchZones) },
            icon = { Icon(imageVector = Icons.Filled.Place, contentDescription = null) },
            label = { Text(stringResource(PresentationR.string.bottom_nav_zones)) },
        )
        NavigationBarItem(
            selected = currentRoute == SAVED_ROUTE,
            onClick = { navController.navigateToTab(Saved) },
            icon = { Icon(imageVector = Icons.Filled.Star, contentDescription = null) },
            label = { Text(stringResource(PresentationR.string.bottom_nav_saved)) },
        )
        NavigationBarItem(
            selected = currentRoute == MAP_ROUTE,
            onClick = { navController.navigateToTab(Map) },
            icon = { Icon(imageVector = Icons.Filled.Map, contentDescription = null) },
            label = { Text(stringResource(PresentationR.string.bottom_nav_map)) },
        )
    }
}

/** Standard bottom-nav tab switch: single top-of-stack instance per tab, restoring saved state. */
internal fun NavHostController.navigateToTab(route: Any) {
    navigate(route) {
        popUpTo(graph.startDestinationId) { saveState = true }
        launchSingleTop = true
        restoreState = true
    }
}
