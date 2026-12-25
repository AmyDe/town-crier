package uk.towncrierapp.app

import android.content.Intent
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.List
import androidx.compose.material.icons.filled.Map
import androidx.compose.material.icons.filled.Place
import androidx.compose.material.icons.filled.Star
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.core.splashscreen.SplashScreen.Companion.installSplashScreen
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.lifecycleScope
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.launch
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.features.forceupdate.ForceUpdateScreen
import uk.towncrierapp.presentation.features.forceupdate.ForceUpdateViewModel
import uk.towncrierapp.presentation.features.login.LoginViewModel
import uk.towncrierapp.presentation.features.login.showingExpiry
import uk.towncrierapp.presentation.links.openExternalLink
import uk.towncrierapp.presentation.session.SessionState
import uk.towncrierapp.presentation.sharing.linkToOpen
import uk.towncrierapp.presentation.sharing.tapToOpen
import uk.towncrierapp.presentation.R as PresentationR

/**
 * Town Crier's single activity. `launchMode="singleTask"` keeps App Link taps routed to this one instance
 * through [onNewIntent].
 */
public class MainActivity : ComponentActivity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        val splashScreen = installSplashScreen()
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        val appGraph = (application as TownCrierApplication).appGraph
        val appearanceCoordinator = appGraph.settings.appearanceCoordinator
        // Held so that a chosen appearance never starts in the system's.
        splashScreen.setKeepOnScreenCondition { !appearanceCoordinator.isLoaded.value }
        lifecycleScope.launch { appearanceCoordinator.load() }
        appGraph.activityHosts.attach(this)
        appGraph.signInRelay.register(this)
        openLink(appGraph, intent, isRecreation = savedInstanceState != null)
        setContent {
            val appearance by appearanceCoordinator.appearance.collectAsStateWithLifecycle()
            SystemBars(this, appearance)
            TownCrierTheme(appearance = appearance) {
                TownCrierApp(appGraph = appGraph)
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        setIntent(intent)
        openLink((application as TownCrierApplication).appGraph, intent, isRecreation = false)
    }

    override fun onDestroy() {
        super.onDestroy()
        (application as TownCrierApplication).appGraph.activityHosts.detach(this, isFinishing)
    }
}

/** Opens whichever an intent carries: an App Link, or the application of a tapped push. */
private fun openLink(
    appGraph: AppGraph,
    intent: Intent,
    isRecreation: Boolean,
) {
    val isFromRecents = intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY != 0
    val link =
        linkToOpen(intent.dataString, isRecreation, isFromRecents)
            ?: tapToOpen(alertExtras(intent), isRecreation, isFromRecents)
    link?.let(appGraph.pendingLinkHolder::linkReceived)
}

private val tabs =
    listOf(
        Tab(Applications, PresentationR.string.bottom_nav_applications, Icons.AutoMirrored.Filled.List),
        Tab(WatchZones, PresentationR.string.bottom_nav_zones, Icons.Filled.Place),
        Tab(Saved, PresentationR.string.bottom_nav_saved, Icons.Filled.Star),
        Tab(MapDestination, PresentationR.string.bottom_nav_map, Icons.Filled.Map),
    )

/** Root routing: the force-update gate, then whatever the [SessionState] calls for. */
@Composable
internal fun TownCrierApp(appGraph: AppGraph) {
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
                    initializer {
                        ForceUpdateViewModel(
                            appGraph.forceUpdate.versionConfigService,
                            appGraph.currentVersion,
                        )
                    }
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
                onUpdateClick = { openStoreListing { context.openExternalLink(it) } },
            )
        } else {
            when (val current = session) {
                SessionState.Restoring -> {
                    LoadingScreen()
                }

                SessionState.SignedOut, SessionState.Expired -> {
                    val login by loginViewModel.uiState.collectAsStateWithLifecycle()
                    AnonymousContent(
                        appGraph = appGraph,
                        login = login.showingExpiry(current == SessionState.Expired),
                        onSignInRequested = loginViewModel::login,
                    )
                }

                is SessionState.SignedIn -> {
                    // Keyed so saved UI state, the back stack included, never crosses to another session.
                    key(current.account.key) {
                        AccountContent(appGraph = appGraph, account = current.account, tabs = tabs)
                    }
                }
            }
        }
    }
}
