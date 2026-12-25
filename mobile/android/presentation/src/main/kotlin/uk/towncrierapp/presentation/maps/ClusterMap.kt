package uk.towncrierapp.presentation.maps

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBars
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.Density
import androidx.compose.ui.unit.IntSize
import com.google.maps.android.compose.Marker
import com.google.maps.android.compose.rememberCameraPositionState
import com.google.maps.android.compose.rememberUpdatedMarkerState
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.map.MapCluster
import uk.towncrierapp.domain.map.MapSize
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.map.ZoneArea
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.components.statusDisplay
import uk.towncrierapp.presentation.features.map.rememberMapMarkerIcons

/**
 * A full-bleed map of one outlined [area] and the pins and bubbles in view. [status] covers the map, [header] sits
 * on a solid ground at the top and [topRow] floats under it. The map is framed below whatever covers its top.
 */
@Composable
internal fun BoxScope.ClusterMap(
    area: ZoneArea,
    framingKey: String,
    showsMap: Boolean,
    clusters: List<MapCluster>,
    zoomTarget: Coordinate?,
    onClusterTapped: (MapCluster) -> Unit,
    onCameraIdle: (MapViewport) -> Unit,
    onZoomed: () -> Unit,
    status: @Composable BoxScope.() -> Unit,
    header: (@Composable ColumnScope.() -> Unit)? = null,
    topRow: @Composable RowScope.() -> Unit = {},
) {
    val density = LocalDensity.current
    val cameraPositionState = rememberCameraPositionState()
    var mapPixels by remember { mutableStateOf(IntSize.Zero) }
    var headerPixels by remember { mutableIntStateOf(0) }
    val coveredPixels = if (header != null) headerPixels else WindowInsets.statusBars.getTop(density)
    // Unknown until the header is measured, or the area would be framed partly underneath it.
    val isMeasured = mapPixels != IntSize.Zero && (header == null || headerPixels > 0)
    val size = if (showsMap && isMeasured) visibleMapSize(mapPixels, coveredPixels, density) else null

    FramedCameraEffect(cameraPositionState, area, framingKey, size, onCameraIdle)
    ZoomTargetEffect(cameraPositionState, zoomTarget, onZoomed)

    if (showsMap) {
        AreaMap(
            cameraPositionState = cameraPositionState,
            modifier = Modifier.fillMaxSize().onSizeChanged { mapPixels = it },
            contentPadding = PaddingValues(top = with(density) { coveredPixels.toDp() }),
        ) {
            ZoneOverlay(area.outline)
            ClusterMarkers(clusters, onClusterTapped)
        }
    }
    status()
    Column(modifier = Modifier.align(Alignment.TopCenter).fillMaxWidth()) {
        if (header != null) {
            Column(
                modifier =
                    Modifier
                        .fillMaxWidth()
                        .background(MaterialTheme.colorScheme.background)
                        .onSizeChanged { headerPixels = it.height }
                        .statusBarsPadding(),
                content = header,
            )
        }
        Row(
            modifier =
                Modifier
                    .fillMaxWidth()
                    .then(if (header != null) Modifier else Modifier.statusBarsPadding())
                    .padding(top = TownCrierSpacing.sm, start = TownCrierSpacing.md, end = TownCrierSpacing.md),
            horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
            content = topRow,
        )
    }
}

private fun visibleMapSize(
    mapPixels: IntSize,
    coveredPixels: Int,
    density: Density,
): MapSize =
    with(density) {
        MapSize(
            widthDp =
                mapPixels.width
                    .toDp()
                    .value
                    .toDouble(),
            heightDp = (mapPixels.height - coveredPixels).toDp().value.toDouble(),
        )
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
