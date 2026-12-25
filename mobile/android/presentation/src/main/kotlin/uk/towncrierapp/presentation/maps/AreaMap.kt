package uk.towncrierapp.presentation.maps

import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.dp
import com.google.android.gms.maps.GoogleMapOptions
import com.google.android.gms.maps.model.LatLng
import com.google.android.gms.maps.model.MapStyleOptions
import com.google.maps.android.compose.CameraPositionState
import com.google.maps.android.compose.Circle
import com.google.maps.android.compose.GoogleMap
import com.google.maps.android.compose.GoogleMapComposable
import com.google.maps.android.compose.MapProperties
import com.google.maps.android.compose.MapUiSettings
import com.google.maps.android.compose.Polygon
import uk.towncrierapp.domain.map.ZoneOutline

private val OUTLINE_WIDTH = 1.5.dp
private const val OUTLINE_FILL_ALPHA = 0.08f
private const val OUTLINE_STROKE_ALPHA = 0.3f

/**
 * A `GoogleMap` in the app's own style: light or dark with the in-app appearance, no points of interest, and none of
 * the SDK's buttons. [contentPadding] keeps the Google attribution clear of anything drawn over the map.
 */
@Composable
internal fun AreaMap(
    cameraPositionState: CameraPositionState,
    modifier: Modifier = Modifier,
    contentPadding: PaddingValues = PaddingValues(),
    options: () -> GoogleMapOptions = { GoogleMapOptions() },
    onMapClick: (LatLng) -> Unit = {},
    onMapLoaded: () -> Unit = {},
    content: @[Composable GoogleMapComposable] () -> Unit,
) {
    val style = mapStyleFor(MaterialTheme.colorScheme.background)
    val context = LocalContext.current
    val styleOptions =
        remember(context, style) { MapStyleOptions.loadRawResourceStyle(context, style.styleRes) }
    GoogleMap(
        modifier = modifier,
        cameraPositionState = cameraPositionState,
        properties = MapProperties(mapStyleOptions = styleOptions),
        uiSettings = MapUiSettings(zoomControlsEnabled = false, mapToolbarEnabled = false),
        mapColorScheme = style.colorScheme,
        contentPadding = contentPadding,
        googleMapOptionsFactory = options,
        onMapClick = onMapClick,
        onMapLoaded = onMapLoaded,
        content = content,
    )
}

/** The amber outline of a zone: a circle, or the custom shape's polygon. */
@Composable
@GoogleMapComposable
internal fun ZoneOverlay(outline: ZoneOutline) {
    val amber = MaterialTheme.colorScheme.primary
    val fill = amber.copy(alpha = OUTLINE_FILL_ALPHA)
    val stroke = amber.copy(alpha = OUTLINE_STROKE_ALPHA)
    val width = with(LocalDensity.current) { OUTLINE_WIDTH.toPx() }
    when (outline) {
        is ZoneOutline.Circle -> {
            Circle(
                center = outline.centre.toLatLng(),
                radius = outline.radiusMetres,
                fillColor = fill,
                strokeColor = stroke,
                strokeWidth = width,
            )
        }

        is ZoneOutline.Polygon -> {
            Polygon(
                points = outline.vertices.map { it.toLatLng() },
                fillColor = fill,
                strokeColor = stroke,
                strokeWidth = width,
            )
        }
    }
}
