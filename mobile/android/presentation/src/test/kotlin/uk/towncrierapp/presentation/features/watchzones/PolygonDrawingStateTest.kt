package uk.towncrierapp.presentation.features.watchzones

import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.WatchZoneBoundary
import uk.towncrierapp.domain.watchzones.WatchZoneBoundaryResult
import uk.towncrierapp.domain.watchzones.aCoordinate
import kotlin.test.assertEquals
import kotlin.test.assertIs
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * The shared vertex-add/move/close/undo rules
 * both [WatchZoneEditorViewModel.onShapeEvent] and
 * [uk.towncrierapp.presentation.features.onboarding.OnboardingViewModel.onShapeEvent]
 * delegate to via [applyShapeEvent]/[resolveShapeForSave] - pure functions,
 * so these tests exercise them directly rather than through either
 * ViewModel. Covers the same behavioural ground as
 * `WatchZoneEditorViewModelShapeModeTest`, one level lower.
 */
class PolygonDrawingStateTest {
    private val triangle =
        listOf(
            Coordinate(latitude = 51.50, longitude = -0.10),
            Coordinate(latitude = 51.51, longitude = -0.09),
            Coordinate(latitude = 51.50, longitude = -0.09),
        )

    private val bowtie =
        listOf(
            Coordinate(latitude = 51.50, longitude = -0.10),
            Coordinate(latitude = 51.51, longitude = -0.09),
            Coordinate(latitude = 51.50, longitude = -0.09),
            Coordinate(latitude = 51.51, longitude = -0.10),
        )

    @Test
    fun `mode select to CUSTOM is ignored when custom boundaries aren't allowed`() {
        val state = PolygonDrawingState()

        val result =
            state.applyShapeEvent(
                WatchZoneShapeEvent.ModeSelected(WatchZoneShapeMode.CUSTOM),
                allowsCustomBoundary = false,
            )

        assertEquals(WatchZoneShapeMode.CIRCLE, result.shapeMode)
    }

    @Test
    fun `mode select to CUSTOM is applied when custom boundaries are allowed`() {
        val state = PolygonDrawingState()

        val result =
            state.applyShapeEvent(
                WatchZoneShapeEvent.ModeSelected(WatchZoneShapeMode.CUSTOM),
                allowsCustomBoundary = true,
            )

        assertEquals(WatchZoneShapeMode.CUSTOM, result.shapeMode)
    }

    @Test
    fun `adding vertices accumulates them in tap order`() {
        var state = PolygonDrawingState()

        triangle.forEach {
            state =
                state.applyShapeEvent(WatchZoneShapeEvent.VertexAdded(it), allowsCustomBoundary = true)
        }

        assertEquals(triangle, state.polygonVertices)
    }

    @Test
    fun `a vertex added at the max vertex cap is ignored`() {
        val fullRing = List(WatchZoneBoundary.MAX_VERTICES) { index -> aCoordinate(latitude = 51.0 + index * 0.001) }
        var state = PolygonDrawingState(polygonVertices = fullRing)

        state =
            state.applyShapeEvent(
                WatchZoneShapeEvent.VertexAdded(aCoordinate(latitude = 60.0)),
                allowsCustomBoundary = true,
            )

        assertEquals(fullRing, state.polygonVertices)
    }

    @Test
    fun `tapping the first point below 3 points reports nothing`() {
        val state = drawn(triangle.take(2)).apply(WatchZoneShapeEvent.FirstVertexTapped)

        assertNull(state.boundaryError)
    }

    @Test
    fun `tapping the first point of a valid shape reports nothing and keeps the points`() {
        val state = drawn(triangle).apply(WatchZoneShapeEvent.FirstVertexTapped)

        assertNull(state.boundaryError)
        assertEquals(triangle, state.polygonVertices)
    }

    @Test
    fun `tapping the first point of a self-intersecting shape says that it crosses itself`() {
        val state = drawn(bowtie).apply(WatchZoneShapeEvent.FirstVertexTapped)

        assertEquals(DomainError.BoundarySelfIntersecting, state.boundaryError)
    }

    @Test
    fun `a point can still be added after the first point was tapped`() {
        val extra = aCoordinate(latitude = 51.505, longitude = -0.08)

        val state =
            drawn(triangle)
                .apply(WatchZoneShapeEvent.FirstVertexTapped)
                .apply(WatchZoneShapeEvent.VertexAdded(extra))

        assertEquals(triangle + extra, state.polygonVertices)
    }

    @Test
    fun `moving a vertex replaces its position without changing the vertex count`() {
        var state = PolygonDrawingState()
        triangle.forEach {
            state =
                state.applyShapeEvent(WatchZoneShapeEvent.VertexAdded(it), allowsCustomBoundary = true)
        }
        val moved = Coordinate(latitude = 51.505, longitude = -0.095)

        state = state.applyShapeEvent(WatchZoneShapeEvent.VertexMoved(1, moved), allowsCustomBoundary = true)

        assertEquals(3, state.polygonVertices.size)
        assertEquals(moved, state.polygonVertices[1])
    }

    @Test
    fun `moving an out-of-range vertex index is ignored`() {
        var state = PolygonDrawingState()
        triangle.forEach {
            state =
                state.applyShapeEvent(WatchZoneShapeEvent.VertexAdded(it), allowsCustomBoundary = true)
        }

        state = state.applyShapeEvent(WatchZoneShapeEvent.VertexMoved(5, aCoordinate()), allowsCustomBoundary = true)

        assertEquals(triangle, state.polygonVertices)
    }

    @Test
    fun `changing the shape clears the last shape error`() {
        val state = drawn(bowtie).apply(WatchZoneShapeEvent.FirstVertexTapped)

        assertNull(state.apply(WatchZoneShapeEvent.UndoRequested).boundaryError)
        assertNull(state.apply(WatchZoneShapeEvent.VertexMoved(0, aCoordinate())).boundaryError)
    }

    @Test
    fun `undo removes the last added vertex`() {
        var state = PolygonDrawingState()
        triangle.forEach {
            state =
                state.applyShapeEvent(WatchZoneShapeEvent.VertexAdded(it), allowsCustomBoundary = true)
        }

        state = state.applyShapeEvent(WatchZoneShapeEvent.UndoRequested, allowsCustomBoundary = true)

        assertEquals(triangle.dropLast(1), state.polygonVertices)
    }

    @Test
    fun `undo on an empty polygon does nothing`() {
        val state =
            PolygonDrawingState().applyShapeEvent(
                WatchZoneShapeEvent.UndoRequested,
                allowsCustomBoundary = true,
            )

        assertTrue(state.polygonVertices.isEmpty())
    }

    @Test
    fun `resolveShapeForSave returns Circle for CIRCLE mode regardless of vertices`() {
        val state = PolygonDrawingState(shapeMode = WatchZoneShapeMode.CIRCLE, polygonVertices = triangle)

        assertEquals(ShapeForSave.Circle, state.resolveShapeForSave())
    }

    @Test
    fun `resolveShapeForSave returns NotReady below 3 points`() {
        assertEquals(ShapeForSave.NotReady, drawn(triangle.take(2)).resolveShapeForSave())
    }

    @Test
    fun `resolveShapeForSave closes the ring of 3 points that were never closed by hand`() {
        val shape = assertIs<ShapeForSave.Custom>(drawn(triangle).resolveShapeForSave())

        val expected = (WatchZoneBoundary.of(triangle) as WatchZoneBoundaryResult.Valid).boundary
        assertEquals(expected, shape.boundary)
    }

    @Test
    fun `resolveShapeForSave names what is wrong with the shape`() {
        val outside = triangle.dropLast(1) + Coordinate(latitude = 48.0, longitude = 2.0)
        val cases =
            mapOf(
                bowtie to DomainError.BoundarySelfIntersecting,
                triangle + triangle.first() + triangle[1] to DomainError.BoundaryDuplicatePoint,
                outside to DomainError.BoundaryOutOfBounds,
            )

        cases.forEach { (points, error) ->
            assertEquals(ShapeForSave.Invalid(error), drawn(points).resolveShapeForSave())
        }
    }

    private fun drawn(points: List<Coordinate>) =
        PolygonDrawingState(shapeMode = WatchZoneShapeMode.CUSTOM, polygonVertices = points)

    private fun PolygonDrawingState.apply(event: WatchZoneShapeEvent) =
        applyShapeEvent(event, allowsCustomBoundary = true)
}
