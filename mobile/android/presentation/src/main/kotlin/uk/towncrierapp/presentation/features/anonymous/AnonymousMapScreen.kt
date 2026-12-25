package uk.towncrierapp.presentation.features.anonymous

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.auth.AuthScreen
import uk.towncrierapp.presentation.designsystem.components.ErrorState
import uk.towncrierapp.presentation.features.login.LoginUiState
import uk.towncrierapp.presentation.features.map.ApplicationSummarySheetContent
import uk.towncrierapp.presentation.features.map.StackedApplicationsSheetContent
import uk.towncrierapp.presentation.maps.ClusterMap

@OptIn(ExperimentalMaterial3Api::class)
@Composable
public fun AnonymousMapRoute(
    viewModel: AnonymousMapViewModel,
    login: LoginUiState,
    onSignInRequested: (AuthScreen) -> Unit,
    onViewFullDetails: (PlanningApplication) -> Unit,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    WithAccountBanner(
        login = login,
        onCreateAccountClick = { onSignInRequested(AuthScreen.SignUp) },
        onSignInClick = { onSignInRequested(AuthScreen.LogIn) },
        modifier = modifier,
    ) {
        AreaClusterMap(state, viewModel)
    }

    state.selectedApplication?.let { application ->
        ModalBottomSheet(onDismissRequest = viewModel::dismissSheet) {
            ApplicationSummarySheetContent(
                application = application,
                isSaved = false,
                onSaveToggleClick = null,
                onViewFullDetailsClick = { viewModel.takeSelectionForDetail()?.let(onViewFullDetails) },
            )
        }
    }
    state.stackedApplications?.let { applications ->
        ModalBottomSheet(onDismissRequest = viewModel::dismissSheet) {
            StackedApplicationsSheetContent(applications = applications, onSelect = viewModel::selectFromStack)
        }
    }
}

@Composable
private fun AreaClusterMap(
    state: AnonymousMapUiState,
    viewModel: AnonymousMapViewModel,
) {
    Box(modifier = Modifier.fillMaxSize()) {
        val area = state.area ?: return@Box
        ClusterMap(
            area = area,
            framingKey = state.framingKey,
            showsMap = true,
            clusters = state.clusters.map { it.cluster },
            zoomTarget = state.zoomTarget,
            onClusterTapped = { tapped ->
                state.clusters.firstOrNull { it.cluster == tapped }?.let(viewModel::onClusterTapped)
            },
            onCameraIdle = viewModel::onCameraIdle,
            onZoomed = viewModel::consumeZoomTarget,
            status = {
                val error = state.error
                if (error != null) {
                    Surface(modifier = Modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
                        ErrorState(error = error, onRetry = viewModel::retry, modifier = Modifier.statusBarsPadding())
                    }
                } else if (state.isLoading && state.clusters.isEmpty()) {
                    CircularProgressIndicator(modifier = Modifier.align(Alignment.Center))
                }
            },
        )
    }
}
