package uk.towncrierapp.app

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.first
import uk.towncrierapp.domain.anonymous.AnonymousArea
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.features.onboarding.OnboardingRoute
import uk.towncrierapp.presentation.features.onboarding.OnboardingViewModel

/** The onboarding wizard, held outside the NavHost for as long as the gate says it is required. */
@Composable
internal fun OnboardingGate(
    appGraph: AppGraph,
    tier: StateFlow<SubscriptionTier>,
    onViewPlans: () -> Unit,
    onOnboardingComplete: () -> Unit,
) {
    // The wizard starts from the area a user saved before signing in, so that is read first.
    val stored by produceState<StoredPrefill?>(initialValue = null, appGraph) {
        value =
            StoredPrefill(
                appGraph.anonymous.areaRepository.area
                    .first(),
            )
    }
    val prefill = stored ?: return LoadingScreen()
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
                            prefill = prefill.area,
                            areas = appGraph.anonymous.areaRepository,
                        )
                    }
                },
        )
    val currentTier by tier.collectAsStateWithLifecycle()
    // Plans opened for a custom shape lead on to drawing it once the tier allows one.
    var wantsCustomShape by rememberSaveable { mutableStateOf(false) }
    LaunchedEffect(viewModel, currentTier) {
        if (wantsCustomShape) {
            viewModel.reconcileTierAfterCustomShapeUpgrade(currentTier)
        } else {
            viewModel.reconcileTierAfterUpgrade(currentTier)
        }
    }
    OnboardingRoute(
        viewModel = viewModel,
        onOnboardingComplete = onOnboardingComplete,
        onViewPlans = {
            wantsCustomShape = false
            onViewPlans()
        },
        onViewCustomShapePlans = {
            wantsCustomShape = true
            onViewPlans()
        },
    )
}

private class StoredPrefill(
    val area: AnonymousArea?,
)
