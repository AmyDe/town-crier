package uk.towncrierapp.app

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.flow.StateFlow
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.features.onboarding.OnboardingRoute
import uk.towncrierapp.presentation.features.onboarding.OnboardingViewModel

/**
 * The paywall composable doesn't exist yet, so the radius step's "Unlock
 * larger zones" chip is hidden rather than routed to a dead tap target.
 */
internal const val PAYWALL_AVAILABLE: Boolean = false

/** The onboarding wizard, held outside the NavHost for as long as the gate says it is required. */
@Composable
internal fun OnboardingGate(
    appGraph: AppGraph,
    tier: StateFlow<SubscriptionTier>,
    onOnboardingComplete: () -> Unit,
) {
    val viewModel: OnboardingViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer {
                        OnboardingViewModel(
                            appGraph.postcodeGeocoder,
                            appGraph.watchZoneRepository,
                            appGraph.onboardingRepository,
                            tier.value,
                            paywallAvailable = PAYWALL_AVAILABLE,
                        )
                    }
                },
        )
    val currentTier by tier.collectAsStateWithLifecycle()
    LaunchedEffect(viewModel, currentTier) { viewModel.reconcileTierAfterUpgrade(currentTier) }
    OnboardingRoute(
        viewModel = viewModel,
        onOnboardingComplete = onOnboardingComplete,
        onUpgradeRequired = {},
    )
}

/** Shown while the stored session or the account's onboarding state is still unknown. */
@Composable
internal fun LoadingScreen(modifier: Modifier = Modifier) {
    Surface(modifier = modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) {
            CircularProgressIndicator(color = MaterialTheme.colorScheme.primary)
        }
    }
}
