package uk.towncrierapp.presentation.features.watchzones

import android.content.res.Configuration
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.size
import androidx.compose.material3.MaterialTheme
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.PathEffect
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalInspectionMode
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import com.google.android.gms.maps.GoogleMapOptions
import com.google.android.gms.maps.model.CameraPosition
import com.google.android.gms.maps.model.Dash
import com.google.android.gms.maps.model.Gap
import com.google.maps.android.compose.Circle
import com.google.maps.android.compose.GoogleMapComposable
import com.google.maps.android.compose.Polygon
import com.google.maps.android.compose.rememberCameraPositionState
import uk.towncrierapp.domain.map.MapSize
import uk.towncrierapp.domain.map.ZoneArea
import uk.towncrierapp.domain.map.ZoneOutline
import uk.towncrierapp.domain.map.cameraFor
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.WatchZoneBoundary
import uk.towncrierapp.domain.watchzones.WatchZoneBoundaryResult
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.polygonPath
import uk.towncrierapp.presentation.maps.AreaMap
import uk.towncrierapp.presentation.maps.toLatLng
import kotlin.math.cos

/**
 * A still picture of a zone: its custom shape, or else its circle, on a lite map. Until the map draws its tiles,
 * which it never does without a Maps key, the outline is drawn alone on a plain ground.
 */
@Composable
internal fun ZonePreview(
    centre: Coordinate,
    radiusMetres: Double,
    boundary: WatchZoneBoundary?,
    modifier: Modifier = Modifier,
) {
    var isMapLoaded by remember { mutableStateOf(false) }
    // The picture repeats the radius and name beside it, so a screen reader skips it.
    Box(modifier = modifier.clip(MaterialTheme.shapes.small).clearAndSetSemantics {}) {
        // A design preview has no map to load.
        if (!LocalInspectionMode.current) {
            LiteZoneMap(
                area = ZoneArea(centre, radiusMetres, boundary),
                onMapLoaded = { isMapLoaded = true },
                modifier = Modifier.matchParentSize(),
            )
        }
        if (!isMapLoaded) {
            ZoneOutlineDrawing(boundary = boundary, modifier = Modifier.matchParentSize())
        }
        // Keeps touches off the map, which would otherwise open Google Maps and take the row's tap.
        Box(modifier = Modifier.matchParentSize().pointerInput(Unit) {})
    }
}

@Composable
private fun LiteZoneMap(
    area: ZoneArea,
    onMapLoaded: () -> Unit,
    modifier: Modifier = Modifier,
) {
    BoxWithConstraints(modifier = modifier) {
        val size = MapSize(maxWidth.value.toDouble(), maxHeight.value.toDouble())
        val cameraPositionState = rememberCameraPositionState { position = area.cameraPosition(size) }
        LaunchedEffect(area, size) { cameraPositionState.position = area.cameraPosition(size) }
        AreaMap(
            cameraPositionState = cameraPositionState,
            modifier = Modifier.fillMaxSize(),
            options = { GoogleMapOptions().liteMode(true) },
            onMapLoaded = onMapLoaded,
        ) {
            ZoneDashedOverlay(area.outline)
        }
    }
}

private fun ZoneArea.cameraPosition(size: MapSize): CameraPosition {
    val view = framing.cameraFor(size)
    return CameraPosition.fromLatLngZoom(view.centre.toLatLng(), view.zoom.toFloat())
}

@Composable
@GoogleMapComposable
private fun ZoneDashedOverlay(outline: ZoneOutline) {
    val color = MaterialTheme.colorScheme.primary
    val fill = color.copy(alpha = FILL_ALPHA)
    val density = LocalDensity.current
    val width = with(density) { STROKE_WIDTH.toPx() }
    val pattern = with(density) { listOf(Dash(DASH_ON.toPx()), Gap(DASH_OFF.toPx())) }
    when (outline) {
        is ZoneOutline.Circle -> {
            Circle(
                center = outline.centre.toLatLng(),
                radius = outline.radiusMetres,
                fillColor = fill,
                strokeColor = color,
                strokePattern = pattern,
                strokeWidth = width,
            )
        }

        is ZoneOutline.Polygon -> {
            Polygon(
                points = outline.vertices.map { it.toLatLng() },
                fillColor = fill,
                strokeColor = color,
                strokePattern = pattern,
                strokeWidth = width,
            )
        }
    }
}

@Composable
private fun ZoneOutlineDrawing(
    boundary: WatchZoneBoundary?,
    modifier: Modifier = Modifier,
) {
    val color = MaterialTheme.colorScheme.primary
    Canvas(
        modifier =
            modifier
                .background(MaterialTheme.colorScheme.surfaceContainerHigh),
    ) {
        if (boundary == null) {
            drawZoneCircle(color)
        } else {
            drawZoneShape(boundary, color)
        }
    }
}

private fun DrawScope.drawZoneCircle(color: Color) {
    val radius = size.minDimension / CIRCLE_VIEW_FACTOR
    drawCircle(color = color.copy(alpha = FILL_ALPHA), radius = radius)
    drawCircle(color = color, radius = radius, style = dashedStroke())
}

private fun DrawScope.drawZoneShape(
    boundary: WatchZoneBoundary,
    color: Color,
) {
    val path = polygonPath(ZoneBoundaryGeometry.canvasVertices(boundary.vertices, size, SHAPE_PADDING.toPx()))
    drawPath(path = path, color = color.copy(alpha = FILL_ALPHA))
    drawPath(path = path, color = color, style = dashedStroke())
}

private fun DrawScope.dashedStroke() =
    Stroke(
        width = STROKE_WIDTH.toPx(),
        pathEffect = PathEffect.dashPathEffect(floatArrayOf(DASH_ON.toPx(), DASH_OFF.toPx())),
    )

// The view is 2.5 radii across, so the circle's radius is the view divided by this.
private const val CIRCLE_VIEW_FACTOR = 2.5f
private const val FILL_ALPHA = 0.2f
private val STROKE_WIDTH = 1.5.dp
private val DASH_ON = 6.dp
private val DASH_OFF = 4.dp
private val SHAPE_PADDING = 6.dp

/** Maps a boundary into canvas pixels: north up, aspect kept, with [padding] on every side. */
internal object ZoneBoundaryGeometry {
    internal fun canvasVertices(
        vertices: List<Coordinate>,
        canvasSize: Size,
        paddingPx: Float = 0f,
    ): List<Offset> {
        if (vertices.isEmpty()) return emptyList()

        val minLongitude = vertices.minOf { it.longitude }
        val maxLongitude = vertices.maxOf { it.longitude }
        val minLatitude = vertices.minOf { it.latitude }
        val maxLatitude = vertices.maxOf { it.latitude }

        // A degree of longitude is shorter than a degree of latitude, by the cosine of the latitude.
        val eastScale = cos(Math.toRadians((minLatitude + maxLatitude) / 2)).toFloat()
        val longitudeSpan = (maxLongitude - minLongitude).toFloat() * eastScale
        val latitudeSpan = (maxLatitude - minLatitude).toFloat()

        val availableWidth = (canvasSize.width - 2f * paddingPx).coerceAtLeast(0f)
        val availableHeight = (canvasSize.height - 2f * paddingPx).coerceAtLeast(0f)

        val scale = fitScale(longitudeSpan, latitudeSpan, availableWidth, availableHeight)
        val scaledWidth = longitudeSpan * scale
        val scaledHeight = latitudeSpan * scale

        // Letterbox: centre the scaled shape within the full canvas rather
        // than stretching it to fill a non-matching aspect ratio.
        val originX = (canvasSize.width - scaledWidth) / 2f
        val originY = (canvasSize.height - scaledHeight) / 2f

        return vertices.map { vertex ->
            Offset(
                x = originX + (vertex.longitude - minLongitude).toFloat() * eastScale * scale,
                // Latitude increases northward (up); Canvas y increases
                // downward, so the highest latitude maps to the smallest y.
                y = originY + (maxLatitude - vertex.latitude).toFloat() * scale,
            )
        }
    }

    /** The uniform scale that fits both spans, or 0 when the boundary is a single point. */
    private fun fitScale(
        longitudeSpan: Float,
        latitudeSpan: Float,
        availableWidth: Float,
        availableHeight: Float,
    ): Float =
        when {
            longitudeSpan <= 0f && latitudeSpan <= 0f -> 0f
            longitudeSpan <= 0f -> availableHeight / latitudeSpan
            latitudeSpan <= 0f -> availableWidth / longitudeSpan
            else -> minOf(availableWidth / longitudeSpan, availableHeight / latitudeSpan)
        }
}

@Preview(name = "circle")
@Preview(name = "circle, dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun ZonePreviewCirclePreview() {
    TownCrierTheme {
        ZonePreview(Coordinate(52.2053, 0.1218), 500.0, boundary = null, modifier = Modifier.size(56.dp))
    }
}
