package uk.towncrierapp.presentation.maps

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import com.google.android.gms.maps.CameraUpdateFactory
import com.google.android.gms.maps.model.CameraPosition
import com.google.maps.android.compose.CameraPositionState
import kotlinx.coroutines.flow.filterNotNull
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.map.CameraView
import uk.towncrierapp.domain.map.MapSize
import uk.towncrierapp.domain.map.MapViewport
import uk.towncrierapp.domain.map.ZoneArea
import uk.towncrierapp.domain.map.framingFor
import uk.towncrierapp.domain.watchzones.Coordinate

/**
 * Frames [area] whenever [key] changes, then reports what is visible each time the camera settles. Does nothing while
 * [size] is `null`. The framed key is saved with the camera, so rotation and process death keep the user's view.
 */
@Composable
internal fun FramedCameraEffect(
    cameraPositionState: CameraPositionState,
    area: ZoneArea,
    key: String,
    size: MapSize?,
    onVisibleRegion: (MapViewport) -> Unit,
) {
    var framedKey by rememberSaveable { mutableStateOf<String?>(null) }
    val report by rememberUpdatedState(onVisibleRegion)
    LaunchedEffect(key, size) {
        if (size == null) return@LaunchedEffect
        framingFor(area, key, framedKey, size)?.let { framing ->
            cameraPositionState.position = framing.view.toCameraPosition()
            framedKey = framing.key
        }
        snapshotFlow { if (cameraPositionState.isMoving) null else cameraPositionState.position }
            .filterNotNull()
            .collect { report(cameraPositionState.visibleViewport(it, size)) }
    }
}

/** Zooms one level in on [target], then calls [onZoomed]. */
@Composable
internal fun ZoomTargetEffect(
    cameraPositionState: CameraPositionState,
    target: Coordinate?,
    onZoomed: () -> Unit,
) {
    val scope = rememberCoroutineScope()
    LaunchedEffect(target) {
        if (target == null) return@LaunchedEffect
        val current = cameraPositionState.position
        val view = CameraView(current.target.toCoordinate(), current.zoom.toDouble()).zoomedInto(target)
        // Launched apart from this effect, which consuming the target cancels.
        scope.launch {
            cameraPositionState.animate(CameraUpdateFactory.newCameraPosition(view.toCameraPosition()))
        }
        onZoomed()
    }
}

private fun CameraView.toCameraPosition(): CameraPosition =
    CameraPosition.fromLatLngZoom(centre.toLatLng(), zoom.toFloat())

// A turned or tilted view is not a rectangle of latitude and longitude, so only the SDK can bound it.
private fun CameraPositionState.visibleViewport(
    position: CameraPosition,
    size: MapSize,
): MapViewport {
    val isTurned = position.bearing != 0f || position.tilt != 0f
    val projected =
        projection
            ?.takeIf { isTurned }
            ?.visibleRegion
            ?.latLngBounds
            ?.toMapViewport()
            ?.takeIf { it.east > it.west }
    return projected ?: CameraView(position.target.toCoordinate(), position.zoom.toDouble()).visibleViewport(size)
}
