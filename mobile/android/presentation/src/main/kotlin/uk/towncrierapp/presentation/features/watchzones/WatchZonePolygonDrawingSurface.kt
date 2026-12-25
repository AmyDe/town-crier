package uk.towncrierapp.presentation.features.watchzones

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import com.google.android.gms.maps.model.CameraPosition
import com.google.maps.android.compose.GoogleMapComposable
import com.google.maps.android.compose.MapsComposeExperimentalApi
import com.google.maps.android.compose.MarkerComposable
import com.google.maps.android.compose.Polygon
import com.google.maps.android.compose.Polyline
import com.google.maps.android.compose.rememberCameraPositionState
import com.google.maps.android.compose.rememberUpdatedMarkerState
import uk.towncrierapp.domain.map.MapSize
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.map.cameraFor
import uk.towncrierapp.domain.map.forDrawing
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.WatchZoneBoundary
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.ChromeTextScale
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.components.holdsFormScroll
import uk.towncrierapp.presentation.maps.AreaMap
import uk.towncrierapp.presentation.maps.toCoordinate
import uk.towncrierapp.presentation.maps.toLatLng

/**
 * The custom-shape drawing surface: tap to add a point, drag to move one, tap the first point to finish, and undo.
 * It only renders and routes gestures; the rules are in [PolygonDrawingState] and [WatchZoneBoundary].
 */
@Composable
internal fun PolygonDrawingSection(
    vertices: List<Coordinate>,
    centre: Coordinate,
    onShapeEvent: (WatchZoneShapeEvent) -> Unit,
    modifier: Modifier = Modifier,
    showsInstructions: Boolean = true,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
        PolygonDrawingMap(
            vertices = vertices,
            centre = centre,
            onMapTap = { coordinate -> onShapeEvent(WatchZoneShapeEvent.VertexAdded(coordinate)) },
            onVertexMoved = { index, coordinate -> onShapeEvent(WatchZoneShapeEvent.VertexMoved(index, coordinate)) },
            onFirstVertexTap = { onShapeEvent(WatchZoneShapeEvent.FirstVertexTapped) },
            modifier = Modifier.fillMaxWidth().height(DRAWING_MAP_HEIGHT).holdsFormScroll(),
        )
        FlowRow(
            modifier = Modifier.fillMaxWidth(),
            horizontalArrangement = Arrangement.SpaceBetween,
            itemVerticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                text = pointCountText(vertices.size),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            TextButton(
                onClick = { onShapeEvent(WatchZoneShapeEvent.UndoRequested) },
                enabled = vertices.isNotEmpty(),
            ) {
                Text(stringResource(R.string.watch_zone_editor_polygon_undo_button))
            }
        }
        if (showsInstructions) {
            Text(
                text = stringResource(R.string.watch_zone_editor_polygon_instructions),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

@Composable
private fun pointCountText(count: Int): String =
    if (count < WatchZoneBoundary.MIN_VERTICES) {
        stringResource(R.string.watch_zone_editor_polygon_points_needed, count, WatchZoneBoundary.MIN_VERTICES)
    } else {
        stringResource(R.string.watch_zone_editor_polygon_points, count)
    }

/**
 * A drag reports only its final position, once `MarkerState.isDragging` goes back to `false`. maps-compose calls
 * either `onMapClick` or a marker's `onClick` for a tap, so no distance check is necessary.
 */
@Composable
private fun PolygonDrawingMap(
    vertices: List<Coordinate>,
    centre: Coordinate,
    onMapTap: (Coordinate) -> Unit,
    onVertexMoved: (Int, Coordinate) -> Unit,
    onFirstVertexTap: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val stroke = MaterialTheme.colorScheme.primary

    // The map's size is needed to frame the points, once, when it first appears.
    BoxWithConstraints(modifier = modifier) {
        val size = MapSize(maxWidth.value.toDouble(), maxHeight.value.toDouble())
        val cameraPositionState =
            rememberCameraPositionState {
                val view = MapViewport.forDrawing(vertices, centre).cameraFor(size)
                position = CameraPosition.fromLatLngZoom(view.centre.toLatLng(), view.zoom.toFloat())
            }
        AreaMap(
            cameraPositionState = cameraPositionState,
            modifier = Modifier.fillMaxSize(),
            onMapClick = { latLng -> onMapTap(latLng.toCoordinate()) },
        ) {
            VertexOverlays(vertices, stroke, onVertexMoved, onFirstVertexTap)
        }
    }
}

@OptIn(MapsComposeExperimentalApi::class)
@Composable
@GoogleMapComposable
private fun VertexOverlays(
    vertices: List<Coordinate>,
    stroke: Color,
    onVertexMoved: (Int, Coordinate) -> Unit,
    onFirstVertexTap: () -> Unit,
) {
    if (vertices.size >= WatchZoneBoundary.MIN_VERTICES) {
        Polygon(
            points = vertices.map { it.toLatLng() },
            fillColor = stroke.copy(alpha = POLYGON_FILL_ALPHA),
            strokeColor = stroke,
            strokeWidth = POLYGON_STROKE_WIDTH_PX,
        )
    } else if (vertices.size >= MIN_POINTS_FOR_OUTLINE) {
        Polyline(points = vertices.map { it.toLatLng() }, color = stroke, width = POLYGON_STROKE_WIDTH_PX)
    }
    vertices.forEachIndexed { index, vertex ->
        val markerState = rememberUpdatedMarkerState(vertex.toLatLng())
        var wasDragging by remember { mutableStateOf(false) }
        val currentOnVertexMoved by rememberUpdatedState(onVertexMoved)
        LaunchedEffect(markerState) {
            snapshotFlow { markerState.isDragging }
                .collect { isDragging ->
                    if (wasDragging && !isDragging) {
                        currentOnVertexMoved(index, markerState.position.toCoordinate())
                    }
                    wasDragging = isDragging
                }
        }
        val number = index + 1
        val description = stringResource(R.string.watch_zone_editor_polygon_point_description, number)
        MarkerComposable(
            number,
            state = markerState,
            anchor = Offset(MARKER_CENTRE, MARKER_CENTRE),
            contentDescription = description,
            draggable = true,
            onClick = {
                if (index == 0) onFirstVertexTap()
                true
            },
        ) {
            VertexPin(number = number, isFirst = index == 0)
        }
    }
}

// The first point is solid, to show where the shape closes. The pin is drawn into a bitmap, so its size is fixed.
@Composable
private fun VertexPin(
    number: Int,
    isFirst: Boolean,
) {
    ChromeTextScale {
        Box(
            modifier =
                Modifier
                    .size(VERTEX_PIN_SIZE)
                    .background(
                        if (isFirst) {
                            MaterialTheme.colorScheme.primary
                        } else {
                            MaterialTheme.colorScheme.primaryContainer
                        },
                        CircleShape,
                    ).border(VERTEX_PIN_BORDER, MaterialTheme.colorScheme.primary, CircleShape),
            contentAlignment = Alignment.Center,
        ) {
            Text(
                text = number.toString(),
                style = MaterialTheme.typography.labelMedium,
                color =
                    if (isFirst) {
                        MaterialTheme.colorScheme.onPrimary
                    } else {
                        MaterialTheme.colorScheme.onPrimaryContainer
                    },
            )
        }
    }
}

private val DRAWING_MAP_HEIGHT = 260.dp
private val VERTEX_PIN_SIZE = 32.dp
private val VERTEX_PIN_BORDER = 2.dp
private const val MARKER_CENTRE = 0.5f
private const val MIN_POINTS_FOR_OUTLINE = 2
private const val POLYGON_FILL_ALPHA = 0.15f
private const val POLYGON_STROKE_WIDTH_PX = 4f
