package uk.towncrierapp.presentation.features.watchzones

import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.WatchZoneBoundary
import uk.towncrierapp.domain.watchzones.WatchZoneBoundaryResult

/** The shape-mode and drawing fields that the zone editor and onboarding share. */
internal data class PolygonDrawingState(
    val shapeMode: WatchZoneShapeMode = WatchZoneShapeMode.CIRCLE,
    val polygonVertices: List<Coordinate> = emptyList(),
    val boundaryError: DomainError? = null,
)

internal fun PolygonDrawingState.applyShapeEvent(
    event: WatchZoneShapeEvent,
    allowsCustomBoundary: Boolean,
): PolygonDrawingState =
    when (event) {
        is WatchZoneShapeEvent.ModeSelected -> withShapeMode(event.mode, allowsCustomBoundary)
        is WatchZoneShapeEvent.VertexAdded -> withVertexAdded(event.coordinate)
        is WatchZoneShapeEvent.VertexMoved -> withVertexMoved(event.index, event.coordinate)
        WatchZoneShapeEvent.FirstVertexTapped -> checked()
        WatchZoneShapeEvent.UndoRequested -> withUndoApplied()
    }

private fun PolygonDrawingState.withShapeMode(
    mode: WatchZoneShapeMode,
    allowsCustomBoundary: Boolean,
): PolygonDrawingState {
    if (mode == WatchZoneShapeMode.CUSTOM && !allowsCustomBoundary) return this
    return copy(shapeMode = mode)
}

private fun PolygonDrawingState.withVertexAdded(coordinate: Coordinate): PolygonDrawingState {
    if (polygonVertices.size >= WatchZoneBoundary.MAX_VERTICES) return this
    return copy(polygonVertices = polygonVertices + coordinate, boundaryError = null)
}

private fun PolygonDrawingState.withVertexMoved(
    index: Int,
    coordinate: Coordinate,
): PolygonDrawingState {
    if (index !in polygonVertices.indices) return this
    val vertices = polygonVertices.toMutableList().also { it[index] = coordinate }
    return copy(polygonVertices = vertices, boundaryError = null)
}

// Says what is wrong with a shape before Save does. Below three points there is nothing to judge.
private fun PolygonDrawingState.checked(): PolygonDrawingState =
    if (polygonVertices.size < WatchZoneBoundary.MIN_VERTICES) {
        this
    } else {
        copy(boundaryError = WatchZoneBoundary.of(polygonVertices).toDomainError())
    }

private fun PolygonDrawingState.withUndoApplied(): PolygonDrawingState =
    copy(polygonVertices = polygonVertices.dropLast(1), boundaryError = null)

private fun WatchZoneBoundaryResult.toDomainError(): DomainError? =
    when (this) {
        is WatchZoneBoundaryResult.Valid -> null
        WatchZoneBoundaryResult.InvalidVertexCount -> DomainError.BoundaryVertexCount
        WatchZoneBoundaryResult.DuplicateVertex -> DomainError.BoundaryDuplicatePoint
        WatchZoneBoundaryResult.OutOfBounds -> DomainError.BoundaryOutOfBounds
        WatchZoneBoundaryResult.SelfIntersecting -> DomainError.BoundarySelfIntersecting
    }

/** What a save or confirm action gets from the current drawing. */
internal sealed interface ShapeForSave {
    data object Circle : ShapeForSave

    data class Custom(
        val boundary: WatchZoneBoundary,
    ) : ShapeForSave

    /** Fewer than three points, which the disabled save button already shows. */
    data object NotReady : ShapeForSave

    data class Invalid(
        val error: DomainError,
    ) : ShapeForSave
}

internal fun PolygonDrawingState.resolveShapeForSave(): ShapeForSave {
    if (shapeMode == WatchZoneShapeMode.CIRCLE) return ShapeForSave.Circle
    if (polygonVertices.size < WatchZoneBoundary.MIN_VERTICES) return ShapeForSave.NotReady
    val result = WatchZoneBoundary.of(polygonVertices)
    return if (result is WatchZoneBoundaryResult.Valid) {
        ShapeForSave.Custom(result.boundary)
    } else {
        ShapeForSave.Invalid(requireNotNull(result.toDomainError()))
    }
}
