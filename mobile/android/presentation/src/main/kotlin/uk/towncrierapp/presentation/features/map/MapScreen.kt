package uk.towncrierapp.presentation.features.map

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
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
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import com.google.maps.android.compose.Marker
import com.google.maps.android.compose.rememberCameraPositionState
import com.google.maps.android.compose.rememberUpdatedMarkerState
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.wireValue
import uk.towncrierapp.domain.map.MapCluster
import uk.towncrierapp.domain.map.MapSize
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierRadius
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.components.CapsuleChip
import uk.towncrierapp.presentation.designsystem.components.ErrorNotice
import uk.towncrierapp.presentation.designsystem.components.ErrorState
import uk.towncrierapp.presentation.designsystem.components.LargeZoneAwareSpinner
import uk.towncrierapp.presentation.designsystem.components.MapSkeleton
import uk.towncrierapp.presentation.designsystem.components.statusDisplay
import uk.towncrierapp.presentation.features.ScreenPhase
import uk.towncrierapp.presentation.maps.AreaMap
import uk.towncrierapp.presentation.maps.FramedCameraEffect
import uk.towncrierapp.presentation.maps.ZoneOverlay
import uk.towncrierapp.presentation.maps.ZoomTargetEffect
import uk.towncrierapp.presentation.maps.toLatLng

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
        onSummaryDismiss = viewModel::clearSelection,
        onSaveToggleClick = viewModel::toggleSaveSelectedApplication,
        onViewFullDetailsClick = { viewModel.takeSelectionForDetail()?.let(onViewFullDetails) },
        onStackedRowSelected = viewModel::selectFromStack,
        onStackedDismiss = viewModel::clearStack,
        onSettingsClick = onSettingsClick,
        onRetry = viewModel::load,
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
    onSummaryDismiss: () -> Unit,
    onSaveToggleClick: () -> Unit,
    onViewFullDetailsClick: () -> Unit,
    onStackedRowSelected: (PlanningApplication) -> Unit,
    onStackedDismiss: () -> Unit,
    onSettingsClick: () -> Unit,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val density = LocalDensity.current
    val cameraPositionState = rememberCameraPositionState()
    val showsMap = state.phase == ScreenPhase.Content || state.phase == ScreenPhase.Empty
    val hasHeader = state.showZonePicker || state.showStatusFilters
    var mapPixels by remember { mutableStateOf(IntSize.Zero) }
    var headerPixels by remember { mutableIntStateOf(0) }
    val coveredPixels = if (hasHeader) headerPixels else WindowInsets.statusBars.getTop(density)
    // Unknown until the header is measured, or the area would be framed partly underneath it.
    val isMeasured = mapPixels != IntSize.Zero && (!hasHeader || headerPixels > 0)
    val size = if (showsMap && isMeasured) visibleMapSize(mapPixels, coveredPixels, density) else null

    FramedCameraEffect(cameraPositionState, state.area, state.framingKey, size, onCameraIdle)
    ZoomTargetEffect(cameraPositionState, state.zoomTarget, onZoomed)

    Box(modifier = modifier.fillMaxSize()) {
        if (showsMap) {
            AreaMap(
                cameraPositionState = cameraPositionState,
                modifier = Modifier.fillMaxSize().onSizeChanged { mapPixels = it },
                contentPadding = PaddingValues(top = with(density) { coveredPixels.toDp() }),
            ) {
                ZoneOverlay(state.area.outline)
                ClusterMarkers(state.clusters, onClusterTapped)
            }
        }
        MapStatus(state = state, onRetry = onRetry)
        Column(modifier = Modifier.align(Alignment.TopCenter).fillMaxWidth()) {
            if (hasHeader) {
                Column(
                    modifier =
                        Modifier
                            .fillMaxWidth()
                            .background(MaterialTheme.colorScheme.background)
                            .onSizeChanged { headerPixels = it.height }
                            .statusBarsPadding(),
                ) {
                    if (state.showZonePicker) {
                        ZonePickerRow(state.zones, state.selectedZone, onZoneSelected)
                    }
                    if (state.showStatusFilters) {
                        StatusFilterRow(state.selectedStatusFilter, onStatusFilterSelected)
                    }
                }
            }
            SettingsButton(
                onClick = onSettingsClick,
                modifier =
                    Modifier
                        .align(Alignment.End)
                        .then(if (hasHeader) Modifier else Modifier.statusBarsPadding())
                        .padding(top = TownCrierSpacing.sm, end = TownCrierSpacing.md),
            )
        }
    }

    val selectedApplication = state.selectedApplication
    if (selectedApplication != null) {
        ModalBottomSheet(onDismissRequest = onSummaryDismiss) {
            ApplicationSummarySheetContent(
                application = selectedApplication,
                isSaved = state.isSelectedApplicationSaved,
                onSaveToggleClick = onSaveToggleClick,
                onViewFullDetailsClick = onViewFullDetailsClick,
            )
        }
    }

    val stackedApplications = state.stackedApplications
    if (stackedApplications != null) {
        ModalBottomSheet(onDismissRequest = onStackedDismiss) {
            StackedApplicationsSheetContent(applications = stackedApplications, onSelect = onStackedRowSelected)
        }
    }
}

private fun visibleMapSize(
    mapPixels: IntSize,
    coveredPixels: Int,
    density: Density,
): MapSize =
    with(density) {
        MapSize(
            widthDp = mapPixels.width.toDp().value.toDouble(),
            heightDp = (mapPixels.height - coveredPixels).toDp().value.toDouble(),
        )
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
            val error = state.error
            if (error != null) {
                Column(
                    modifier =
                        Modifier
                            .align(Alignment.Center)
                            .padding(TownCrierSpacing.xl)
                            .clip(RoundedCornerShape(TownCrierRadius.md))
                            .background(MaterialTheme.colorScheme.surface)
                            .verticalScroll(rememberScrollState())
                            .padding(vertical = TownCrierSpacing.sm),
                ) {
                    ErrorNotice(error = error, onRetry = onRetry)
                }
            }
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

@Composable
private fun ClusterMarkers(
    clusters: List<MapCluster>,
    onClusterTapped: (MapCluster) -> Unit,
) {
    val icons = rememberMapMarkerIcons()
    clusters.forEach { cluster ->
        key(cluster.id) {
            val status = cluster.memberStatus ?: ApplicationStatus.Unknown("")
            val label =
                if (cluster.isSingleMember) {
                    statusDisplay(status).label
                } else {
                    stringResource(R.string.map_cluster_description, cluster.count)
                }
            Marker(
                state = rememberUpdatedMarkerState(cluster.coordinate.toLatLng()),
                contentDescription = label,
                title = label,
                icon = if (cluster.isSingleMember) icons.statusIcon(status) else icons.bubbleIcon(cluster.count),
                anchor = Offset(0.5f, 0.5f),
                zIndex = if (cluster.isSingleMember) 0f else 1f,
                onClick = {
                    onClusterTapped(cluster)
                    true
                },
            )
        }
    }
}

@Composable
private fun ZonePickerRow(
    zones: List<WatchZone>,
    selectedZone: WatchZone?,
    onZoneSelected: (WatchZone) -> Unit,
) {
    LazyRow(
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
        contentPadding = PaddingValues(horizontal = TownCrierSpacing.md, vertical = TownCrierSpacing.sm),
    ) {
        items(zones, key = { it.id.value }) { zone ->
            CapsuleChip(label = zone.name, selected = zone.id == selectedZone?.id, onClick = { onZoneSelected(zone) })
        }
    }
}

/** `null` represents "All" — the map has no unread filter, only All|Status. */
private val STATUS_FILTER_OPTIONS: List<ApplicationStatus?> =
    listOf(
        null,
        ApplicationStatus.Undecided,
        ApplicationStatus.Permitted,
        ApplicationStatus.Conditions,
        ApplicationStatus.Rejected,
        ApplicationStatus.Withdrawn,
        ApplicationStatus.Appealed,
    )

@Composable
private fun StatusFilterRow(
    selected: ApplicationStatus?,
    onSelected: (ApplicationStatus?) -> Unit,
) {
    LazyRow(
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
        contentPadding = PaddingValues(horizontal = TownCrierSpacing.md, vertical = TownCrierSpacing.sm),
    ) {
        items(STATUS_FILTER_OPTIONS, key = { it?.wireValue ?: "All" }) { status ->
            CapsuleChip(
                label = statusFilterLabel(status),
                selected = status == selected,
                onClick = { onSelected(status) },
            )
        }
    }
}

@Composable
private fun statusFilterLabel(status: ApplicationStatus?): String =
    when (status) {
        null -> stringResource(R.string.map_status_filter_all)
        ApplicationStatus.Undecided -> stringResource(R.string.application_status_pending)
        ApplicationStatus.Permitted -> stringResource(R.string.application_status_permitted)
        ApplicationStatus.Conditions -> stringResource(R.string.application_status_conditions)
        ApplicationStatus.Rejected -> stringResource(R.string.application_status_rejected)
        ApplicationStatus.Withdrawn -> stringResource(R.string.application_status_withdrawn)
        ApplicationStatus.Appealed -> stringResource(R.string.application_status_appealed)
        else -> status.wireValue
    }
