package uk.towncrierapp.app

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.flow.StateFlow
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.features.onboarding.OnboardingRoute
import uk.towncrierapp.presentation.features.onboarding.OnboardingViewModel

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
                            appGraph.watchZones.postcodeGeocoder,
                            appGraph.watchZones.repository,
                            appGraph.onboarding.repository,
                            tier.value,
                        )
                    }
                },
        )
    val currentTier by tier.collectAsStateWithLifecycle()
    LaunchedEffect(viewModel, currentTier) { viewModel.reconcileTierAfterUpgrade(currentTier) }
    OnboardingRoute(viewModel = viewModel, onOnboardingComplete = onOnboardingComplete)
}
