package uk.towncrierapp.app

import androidx.activity.compose.LocalActivity
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.compose.ui.window.DialogWindowProvider
import androidx.core.view.WindowCompat
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import uk.towncrierapp.domain.legal.LegalDocumentType
import uk.towncrierapp.presentation.features.conversion.AreaConversionViewModel
import uk.towncrierapp.presentation.features.legal.LegalDocumentRoute
import uk.towncrierapp.presentation.features.legal.LegalDocumentViewModel
import uk.towncrierapp.presentation.features.paywall.ClaimedPurchaseDialog
import uk.towncrierapp.presentation.features.paywall.PaywallCatalog
import uk.towncrierapp.presentation.features.paywall.PaywallRoute
import uk.towncrierapp.presentation.features.paywall.PaywallViewModel
import uk.towncrierapp.presentation.features.paywall.PurchaseFlow
import uk.towncrierapp.presentation.session.AccountViewModel

// A window of its own, so that screen readers cannot reach what it covers.
private val FULL_SCREEN = DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)

/** Resolves the tier again when the app comes back and when Play reports a change. */
@Composable
internal fun PurchaseUpdates(
    appGraph: AppGraph,
    account: AccountViewModel,
) {
    LifecycleResumeEffect(account) {
        account.onResume()
        onPauseOrDispose {}
    }
    LaunchedEffect(account) {
        appGraph.billing.store.updates
            .collect { account.refreshTier() }
    }
}

/** A zone the plan has no room for opens the plans instead of showing an error. */
@Composable
internal fun ConversionPlanRefusal(
    conversion: AreaConversionViewModel,
    openPlans: () -> Unit,
) {
    val state by conversion.uiState.collectAsStateWithLifecycle()
    LaunchedEffect(state.isPlanRefused) {
        if (state.isPlanRefused) {
            openPlans()
            conversion.onPlansShown()
        }
    }
}

/** The paywall and the purchase alert, over whatever the account is showing. */
@Composable
internal fun AccountBillingWindows(
    appGraph: AppGraph,
    account: AccountViewModel,
    purchases: AccountPurchases,
) {
    val isOpen by account.isPaywallOpen.collectAsStateWithLifecycle()
    val claimed by account.coordinator.isPurchaseClaimedElsewhere.collectAsStateWithLifecycle()
    if (isOpen) PaywallWindow(appGraph, account, purchases)
    if (claimed) ClaimedPurchaseDialog(onDismiss = account.coordinator::dismissClaimedPurchase)
}

@Composable
private fun PaywallWindow(
    appGraph: AppGraph,
    account: AccountViewModel,
    purchases: AccountPurchases,
) {
    val billing = appGraph.billing
    val paywall: PaywallViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer {
                        PaywallViewModel(
                            PaywallCatalog(
                                billing.store,
                                billing.server,
                                purchases.sync,
                                appGraph.userProfileRepository,
                                billing.boughtPlans,
                            ),
                            PurchaseFlow(
                                billing.store,
                                purchases.sync,
                                billing.boughtPlans,
                                appGraph.authenticationService,
                                onPurchasesChanged = account.coordinator::refreshTier,
                            ),
                            appGraph.settings.notificationPermission,
                            account.coordinator.subscriptionTier,
                        )
                    }
                },
        )
    var document by rememberSaveable { mutableStateOf<LegalDocumentType?>(null) }
    val close = {
        paywall.onClosed()
        account.closePaywall()
    }
    Dialog(onDismissRequest = close, properties = FULL_SCREEN) {
        MatchSystemBars()
        PaywallRoute(
            viewModel = paywall,
            onClose = close,
            onPrivacyPolicyClick = { document = LegalDocumentType.PRIVACY_POLICY },
            onTermsOfServiceClick = { document = LegalDocumentType.TERMS_OF_SERVICE },
        )
    }
    document?.let { type -> LegalWindow(appGraph, type, onClose = { document = null }) }
}

@Composable
private fun LegalWindow(
    appGraph: AppGraph,
    type: LegalDocumentType,
    onClose: () -> Unit,
) {
    val document: LegalDocumentViewModel =
        viewModel(
            key = "paywall-${type.name}",
            factory = viewModelFactory { initializer { LegalDocumentViewModel(appGraph.legal.repository, type) } },
        )
    Dialog(onDismissRequest = onClose, properties = FULL_SCREEN) {
        MatchSystemBars()
        LegalDocumentRoute(viewModel = document, onBack = onClose)
    }
}

// A dialog window does not inherit the icon colours of the Activity's system bars.
@Composable
private fun MatchSystemBars() {
    val view = LocalView.current
    val activityWindow = LocalActivity.current?.window ?: return
    SideEffect {
        val window = (view.parent as? DialogWindowProvider)?.window ?: return@SideEffect
        val from = WindowCompat.getInsetsController(activityWindow, activityWindow.decorView)
        WindowCompat.getInsetsController(window, view).apply {
            isAppearanceLightStatusBars = from.isAppearanceLightStatusBars
            isAppearanceLightNavigationBars = from.isAppearanceLightNavigationBars
        }
    }
}
