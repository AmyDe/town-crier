package uk.towncrierapp.presentation.features.map

import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Surface
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.map.MapCluster
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierRadius
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.components.ErrorNotice
import uk.towncrierapp.presentation.designsystem.components.ErrorState
import uk.towncrierapp.presentation.designsystem.components.LargeZoneAwareSpinner
import uk.towncrierapp.presentation.designsystem.components.MapSkeleton
import uk.towncrierapp.presentation.features.ScreenPhase
import uk.towncrierapp.presentation.maps.ClusterMap

/** The Map tab: the selected zone full-bleed, with its pins and bubbles for whatever is in view. */
@Composable
public fun MapRoute(
    viewModel: MapViewModel,
    onSettingsClick: () -> Unit,
    onViewFullDetails: (PlanningApplication) -> Unit,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    MapScreen(
        state = state,
        onZoneSelected = viewModel::selectZone,
        onStatusFilterSelected = viewModel::applyStatusFilter,
        onClusterTapped = viewModel::onClusterTapped,
        onCameraIdle = viewModel::onCameraIdle,
        onZoomed = viewModel::consumeZoomTarget,
        onSheetDismiss = viewModel::dismissSheet,
        onSaveToggleClick = viewModel::toggleSaveSelectedApplication,
        onViewFullDetailsClick = { viewModel.takeSelectionForDetail()?.let(onViewFullDetails) },
        onStackedRowSelected = viewModel::selectFromStack,
        onSettingsClick = onSettingsClick,
        onRetry = viewModel::retry,
        onRetrySave = viewModel::retryFailedSave,
        modifier = modifier,
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun MapScreen(
    state: MapUiState,
    onZoneSelected: (WatchZone) -> Unit,
    onStatusFilterSelected: (ApplicationStatus?) -> Unit,
    onClusterTapped: (MapCluster) -> Unit,
    onCameraIdle: (MapViewport) -> Unit,
    onZoomed: () -> Unit,
    onSheetDismiss: () -> Unit,
    onSaveToggleClick: () -> Unit,
    onViewFullDetailsClick: () -> Unit,
    onStackedRowSelected: (PlanningApplication) -> Unit,
    onSettingsClick: () -> Unit,
    onRetry: () -> Unit,
    onRetrySave: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Box(modifier = modifier.fillMaxSize()) {
        ZoneMap(
            state = state,
            onClusterTapped = onClusterTapped,
            onCameraIdle = onCameraIdle,
            onZoomed = onZoomed,
            onRetry = onRetry,
            onRetrySave = onRetrySave,
            header = {
                if (state.showZonePicker) {
                    ZonePickerRow(state.zones, state.selectedZone, onZoneSelected)
                }
                if (state.showStatusFilters) {
                    StatusFilterRow(state.selectedStatusFilter, onStatusFilterSelected)
                }
            },
            onSettingsClick = onSettingsClick,
        )
    }

    val selectedApplication = state.selectedApplication
    if (selectedApplication != null) {
        ModalBottomSheet(onDismissRequest = onSheetDismiss) {
            ApplicationSummarySheetContent(
                application = selectedApplication,
                isSaved = state.isSelectedApplicationSaved,
                saveError = state.saveError,
                onSaveToggleClick = onSaveToggleClick,
                onViewFullDetailsClick = onViewFullDetailsClick,
            )
        }
    }

    val stackedApplications = state.stackedApplications
    if (stackedApplications != null) {
        ModalBottomSheet(onDismissRequest = onSheetDismiss) {
            StackedApplicationsSheetContent(applications = stackedApplications, onSelect = onStackedRowSelected)
        }
    }
}

/** The map and what floats over it: the [header] chips, the settings button and the load state. */
@Composable
private fun BoxScope.ZoneMap(
    state: MapUiState,
    onClusterTapped: (MapCluster) -> Unit,
    onCameraIdle: (MapViewport) -> Unit,
    onZoomed: () -> Unit,
    onRetry: () -> Unit,
    onRetrySave: () -> Unit,
    header: @Composable ColumnScope.() -> Unit,
    onSettingsClick: () -> Unit,
) {
    val showsMap = state.phase == ScreenPhase.Content || state.phase == ScreenPhase.Empty
    ClusterMap(
        area = state.area,
        framingKey = state.framingKey,
        showsMap = showsMap,
        clusters = state.clusters,
        zoomTarget = state.zoomTarget,
        onClusterTapped = onClusterTapped,
        onCameraIdle = onCameraIdle,
        onZoomed = onZoomed,
        status = { MapStatus(state = state, onRetry = onRetry) },
        header = header.takeIf { state.showZonePicker || state.showStatusFilters },
    ) {
        Box(modifier = Modifier.weight(1f)) {
            if (showsMap) {
                FailureNotice(
                    state = state,
                    onRetry = onRetry,
                    onTapRetry = onClusterTapped,
                    onRetrySave = onRetrySave,
                )
            }
        }
        SettingsButton(onClick = onSettingsClick)
    }
}

/** What failed while the map stayed up: the last tap, or else a bookmark, or else a read. */
@Composable
private fun FailureNotice(
    state: MapUiState,
    onRetry: () -> Unit,
    onTapRetry: (MapCluster) -> Unit,
    onRetrySave: () -> Unit,
) {
    val tap = state.tapFailure
    val save = state.closedSaveFailure
    val error = tap?.error ?: save?.error ?: state.error ?: return
    Surface(
        modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
        shape = RoundedCornerShape(TownCrierRadius.md),
        color = MaterialTheme.colorScheme.surface,
        shadowElevation = 4.dp,
    ) {
        ErrorNotice(
            error = error,
            onRetry = {
                when {
                    tap != null -> onTapRetry(tap.cluster)
                    save != null -> onRetrySave()
                    else -> onRetry()
                }
            },
        )
    }
}

/** Everything that says how the map is doing: the first load, a failure, or a spinner for new pins. */
@Composable
private fun BoxScope.MapStatus(
    state: MapUiState,
    onRetry: () -> Unit,
) {
    when (val phase = state.phase) {
        ScreenPhase.Loading -> {
            MapSkeleton(modifier = Modifier.matchParentSize().statusBarsPadding())
            Spinner(state)
        }

        is ScreenPhase.Failed -> {
            ErrorState(error = phase.error, onRetry = onRetry, modifier = Modifier.fillMaxSize().statusBarsPadding())
        }

        else -> {
            if (state.isLoading || state.showsLargeZoneLoadingMessage) {
                Spinner(state)
            }
        }
    }
}

@Composable
private fun BoxScope.Spinner(state: MapUiState) {
    LargeZoneAwareSpinner(
        showsLargeZoneMessage = state.showsLargeZoneLoadingMessage,
        modifier = Modifier.align(Alignment.Center).padding(TownCrierSpacing.xl),
    )
}

@Composable
private fun SettingsButton(
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(
        modifier = modifier,
        shape = CircleShape,
        color = MaterialTheme.colorScheme.surface,
        shadowElevation = 4.dp,
    ) {
        IconButton(onClick = onClick) {
            Icon(
                imageVector = Icons.Filled.Settings,
                contentDescription = stringResource(R.string.settings_content_description),
            )
        }
    }
}
