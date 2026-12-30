package uk.towncrierapp.app

import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.exclude
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBars
import androidx.compose.material3.Scaffold
import androidx.compose.material3.ScaffoldDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.LocalViewModelStoreOwner
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.compose.currentBackStackEntryAsState
import androidx.navigation.compose.rememberNavController
import uk.towncrierapp.presentation.auth.OnboardingPresentation
import uk.towncrierapp.presentation.features.LeaveGuard
import uk.towncrierapp.presentation.features.conversion.AreaConversionSheet
import uk.towncrierapp.presentation.reviewprompt.recordUpgrade
import uk.towncrierapp.presentation.session.AccountEntities
import uk.towncrierapp.presentation.session.AccountScope
import uk.towncrierapp.presentation.session.AccountViewModel

/** Everything belonging to one account: its ViewModels live in [account], then the onboarding gate and shell. */
@Composable
internal fun AccountContent(
    appGraph: AppGraph,
    account: AccountScope,
    tabs: List<Tab>,
) {
    CompositionLocalProvider(LocalViewModelStoreOwner provides account) {
        val purchases: AccountPurchases =
            viewModel(
                factory = viewModelFactory { initializer { AccountPurchases(appGraph.billing.newPurchaseSync()) } },
            )
        val accountViewModel = accountViewModel(appGraph, purchases)
        val coordinator = accountViewModel.coordinator
        LaunchedEffect(coordinator) { appGraph.reviewPrompt.tracker.recordUpgrade(coordinator.subscriptionTier) }
        val onboardingPresentation by coordinator.onboardingPresentation.collectAsStateWithLifecycle()
        val navController = rememberNavController()
        val leaveGuard = remember { LeaveGuard() }
        val conversion = areaConversionViewModel(appGraph, account)
        PurchaseUpdates(appGraph, accountViewModel)
        ConversionPlanRefusal(conversion, accountViewModel::openPaywall)

        when (onboardingPresentation) {
            OnboardingPresentation.Undetermined -> {
                LoadingScreen()
            }

            OnboardingPresentation.Required -> {
                OnboardingGate(
                    appGraph = appGraph,
                    tier = coordinator.subscriptionTier,
                    onViewPlans = accountViewModel::openPaywall,
                    onOnboardingComplete = {
                        conversion.offerAfterOnboarding()
                        coordinator.onOnboardingCompleted()
                    },
                )
            }

            OnboardingPresentation.NotRequired -> {
                val entities: AccountEntities =
                    viewModel(
                        viewModelStoreOwner = account,
                        factory = viewModelFactory { initializer { AccountEntities() } },
                    )
                AuthedShell(
                    shell =
                        Shell(appGraph, account, entities, accountViewModel, navController, leaveGuard),
                    tabs = tabs,
                )
                AreaConversionSheet(conversion)
            }
        }
        // Last, so that the plans and their alerts sit above any sheet already open.
        AccountBillingWindows(appGraph, accountViewModel, purchases)
    }
}

/** Bottom navigation around the NavHost. Each tab's own top app bar carries the settings action. */
@Composable
private fun AuthedShell(
    shell: Shell,
    tabs: List<Tab>,
    modifier: Modifier = Modifier,
) {
    val backStackEntry by shell.navController.currentBackStackEntryAsState()

    Scaffold(
        modifier = modifier,
        // Each screen insets itself below the status bar, so that the map can run underneath it.
        contentWindowInsets = ScaffoldDefaults.contentWindowInsets.exclude(WindowInsets.statusBars),
        bottomBar = {
            BottomBar(
                tabs = tabs,
                currentEntry = backStackEntry,
                navController = shell.navController,
                leaveGuard = shell.leaveGuard,
            )
        },
    ) { contentPadding ->
        // Consumed so that the screens' own app bars and scaffolds do not add the insets again.
        ShellNavHost(shell = shell, modifier = Modifier.padding(contentPadding).consumeWindowInsets(contentPadding))
        // After the NavHost, which sets the graph that navigating needs. Scaffold composes this later than its caller.
        DeepLinkDispatcher(shell)
    }
}

@Composable
private fun accountViewModel(
    appGraph: AppGraph,
    purchases: AccountPurchases,
): AccountViewModel =
    viewModel(
        factory =
            viewModelFactory {
                initializer {
                    AccountViewModel(
                        appGraph.newAuthCoordinator(purchases.sync),
                        onPaywallOpened = appGraph.reviewPrompt.tracker::suppressThisSession,
                    )
                }
            },
    )
