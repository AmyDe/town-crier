package uk.towncrierapp.presentation.features.watchzones

import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.FakePostcodeGeocoder
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.FakeWorkTagCatalogRepository
import uk.towncrierapp.domain.watchzones.WatchZoneBoundary
import uk.towncrierapp.domain.watchzones.WatchZoneBoundaryResult
import uk.towncrierapp.domain.watchzones.aCoordinate
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

// Thin wrappers over the single WatchZoneEditorViewModel.onShapeEvent entry
// point (see WatchZoneShapeEvent) so this test's bodies read as one action
// per line, same as production call sites did before the events consolidated
// the ViewModel's public surface for detekt's TooManyFunctions budget.
private fun WatchZoneEditorViewModel.selectShapeMode(mode: WatchZoneShapeMode) =
    onShapeEvent(WatchZoneShapeEvent.ModeSelected(mode))

private fun WatchZoneEditorViewModel.addPolygonVertex(coordinate: Coordinate) =
    onShapeEvent(WatchZoneShapeEvent.VertexAdded(coordinate))

private fun WatchZoneEditorViewModel.movePolygonVertex(
    index: Int,
    coordinate: Coordinate,
) = onShapeEvent(WatchZoneShapeEvent.VertexMoved(index, coordinate))

private fun WatchZoneEditorViewModel.tapFirstPoint() = onShapeEvent(WatchZoneShapeEvent.FirstVertexTapped)

private fun WatchZoneEditorViewModel.undoLastPolygonAction() = onShapeEvent(WatchZoneShapeEvent.UndoRequested)

/**
 * Shape-mode toggle + polygon-drawing state machine: Circle/Custom shape
 * selection gated on [WatchZoneEditorUiState.allowsCustomBoundary], vertex
 * add/drag/undo, the minimum-3-vertex gate on closing, and the boundary that
 * reaches `save()`.
 */
@ExtendWith(MainDispatcherExtension::class)
class WatchZoneEditorViewModelShapeModeTest {
    private fun makeViewModel(
        tier: SubscriptionTier,
        repository: FakeWatchZoneRepository = FakeWatchZoneRepository(),
        editingZone: uk.towncrierapp.domain.watchzones.WatchZone? = null,
    ) = WatchZoneEditorViewModel(
        FakePostcodeGeocoder(),
        repository,
        MutableStateFlow(tier),
        editingZone = editingZone,
        catalogRepository = FakeWorkTagCatalogRepository(),
    )

    private fun geocodedViewModel(
        tier: SubscriptionTier,
        repository: FakeWatchZoneRepository = FakeWatchZoneRepository(),
    ): WatchZoneEditorViewModel {
        val geocoder = FakePostcodeGeocoder(Result.success(aCoordinate()))
        val viewModel =
            WatchZoneEditorViewModel(
                geocoder,
                repository,
                MutableStateFlow(tier),
                catalogRepository = FakeWorkTagCatalogRepository(),
            )
        viewModel.updateName("Home")
        viewModel.updatePostcode("CB1 2AD")
        viewModel.submitPostcode()
        return viewModel
    }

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
    fun `a free tier editor exposes no path to custom shape mode`() {
        val viewModel = makeViewModel(SubscriptionTier.FREE)
        assertFalse(viewModel.uiState.value.allowsCustomBoundary)

        viewModel.selectShapeMode(WatchZoneShapeMode.CUSTOM)

        assertEquals(WatchZoneShapeMode.CIRCLE, viewModel.uiState.value.shapeMode)
    }

    @Test
    fun `a personal tier editor can select custom shape mode`() {
        val viewModel = makeViewModel(SubscriptionTier.PERSONAL)
        assertTrue(viewModel.uiState.value.allowsCustomBoundary)

        viewModel.selectShapeMode(WatchZoneShapeMode.CUSTOM)

        assertEquals(WatchZoneShapeMode.CUSTOM, viewModel.uiState.value.shapeMode)
    }

    @Test
    fun `a pro tier editor can select custom shape mode`() {
        val viewModel = makeViewModel(SubscriptionTier.PRO)
        assertTrue(viewModel.uiState.value.allowsCustomBoundary)
    }

    @Test
    fun `switching back to circle mode after drawing keeps the drawn vertices`() {
        val viewModel = makeViewModel(SubscriptionTier.PERSONAL)
        viewModel.selectShapeMode(WatchZoneShapeMode.CUSTOM)
        triangle.forEach(viewModel::addPolygonVertex)

        viewModel.selectShapeMode(WatchZoneShapeMode.CIRCLE)

        assertEquals(triangle, viewModel.uiState.value.polygonVertices)
    }

    @Test
    fun `adding vertices accumulates them in tap order`() {
        val viewModel = makeViewModel(SubscriptionTier.PERSONAL)
        viewModel.selectShapeMode(WatchZoneShapeMode.CUSTOM)

        triangle.forEach(viewModel::addPolygonVertex)

        assertEquals(triangle, viewModel.uiState.value.polygonVertices)
    }

    @Test
    fun `tapping the first point of a self-intersecting shape shows the reason`() {
        val viewModel = makeViewModel(SubscriptionTier.PERSONAL)
        viewModel.selectShapeMode(WatchZoneShapeMode.CUSTOM)
        bowtie.forEach(viewModel::addPolygonVertex)

        viewModel.tapFirstPoint()

        assertEquals(DomainError.BoundarySelfIntersecting, viewModel.uiState.value.bannerError)
    }

    @Test
    fun `moving a vertex replaces its position without changing the vertex count`() {
        val viewModel = makeViewModel(SubscriptionTier.PERSONAL)
        viewModel.selectShapeMode(WatchZoneShapeMode.CUSTOM)
        triangle.forEach(viewModel::addPolygonVertex)
        val moved = Coordinate(latitude = 51.505, longitude = -0.095)

        viewModel.movePolygonVertex(1, moved)

        val vertices = viewModel.uiState.value.polygonVertices
        assertEquals(3, vertices.size)
        assertEquals(moved, vertices[1])
    }

    @Test
    fun `moving an out-of-range vertex index is ignored`() {
        val viewModel = makeViewModel(SubscriptionTier.PERSONAL)
        viewModel.selectShapeMode(WatchZoneShapeMode.CUSTOM)
        triangle.forEach(viewModel::addPolygonVertex)

        viewModel.movePolygonVertex(5, aCoordinate())

        assertEquals(triangle, viewModel.uiState.value.polygonVertices)
    }

    @Test
    fun `undo removes the last added vertex`() {
        val viewModel = makeViewModel(SubscriptionTier.PERSONAL)
        viewModel.selectShapeMode(WatchZoneShapeMode.CUSTOM)
        triangle.forEach(viewModel::addPolygonVertex)

        viewModel.undoLastPolygonAction()

        assertEquals(triangle.dropLast(1), viewModel.uiState.value.polygonVertices)
    }

    @Test
    fun `undo on an empty polygon does nothing`() {
        val viewModel = makeViewModel(SubscriptionTier.PERSONAL)
        viewModel.selectShapeMode(WatchZoneShapeMode.CUSTOM)

        viewModel.undoLastPolygonAction()

        assertTrue(
            viewModel.uiState.value.polygonVertices
                .isEmpty(),
        )
    }

    @Test
    fun `save is enabled in custom mode from the third point, without closing the shape`() {
        val viewModel = geocodedViewModel(SubscriptionTier.PERSONAL)
        viewModel.selectShapeMode(WatchZoneShapeMode.CUSTOM)
        assertFalse(viewModel.uiState.value.isSaveEnabled)

        triangle.take(2).forEach(viewModel::addPolygonVertex)
        assertFalse(viewModel.uiState.value.isSaveEnabled)

        viewModel.addPolygonVertex(triangle[2])
        assertTrue(viewModel.uiState.value.isSaveEnabled)
    }

    @Test
    fun `saving below 3 points does nothing`() {
        val repository = FakeWatchZoneRepository()
        val viewModel = geocodedViewModel(SubscriptionTier.PERSONAL, repository)
        viewModel.selectShapeMode(WatchZoneShapeMode.CUSTOM)
        triangle.take(2).forEach(viewModel::addPolygonVertex)

        viewModel.save()

        assertTrue(repository.createCalls.isEmpty())
    }

    @Test
    fun `saving a shape that crosses itself sends nothing and says why`() {
        val repository = FakeWatchZoneRepository()
        val viewModel = geocodedViewModel(SubscriptionTier.PERSONAL, repository)
        viewModel.selectShapeMode(WatchZoneShapeMode.CUSTOM)
        bowtie.forEach(viewModel::addPolygonVertex)

        viewModel.save()

        assertTrue(repository.createCalls.isEmpty())
        assertEquals(DomainError.BoundarySelfIntersecting, viewModel.uiState.value.bannerError)
    }

    @Test
    fun `saving a drawn custom shape sends the closed boundary`() {
        val repository = FakeWatchZoneRepository()
        val viewModel = geocodedViewModel(SubscriptionTier.PERSONAL, repository)
        viewModel.selectShapeMode(WatchZoneShapeMode.CUSTOM)
        triangle.forEach(viewModel::addPolygonVertex)

        viewModel.save()

        val expectedBoundary = (WatchZoneBoundary.of(triangle) as WatchZoneBoundaryResult.Valid).boundary
        val saved = repository.createCalls.single()
        assertEquals(expectedBoundary, saved.boundary)
        assertEquals(expectedBoundary.centroid, saved.centre)
        assertEquals(expectedBoundary.enclosingRadiusMetres, saved.radiusMetres)
        assertTrue(viewModel.uiState.value.saveCompleted)
    }

    @Test
    fun `saving a circle mode zone sends no boundary`() {
        val repository = FakeWatchZoneRepository()
        val viewModel = geocodedViewModel(SubscriptionTier.PERSONAL, repository)

        viewModel.save()

        assertNull(repository.createCalls.single().boundary)
    }

    @Test
    fun `editing an existing custom-shape zone pre-fills the drawn vertices and shape mode`() {
        val boundary = (WatchZoneBoundary.of(triangle) as WatchZoneBoundaryResult.Valid).boundary
        val zone = aWatchZone(boundary = boundary)
        val viewModel = makeViewModel(SubscriptionTier.PERSONAL, editingZone = zone)

        val state = viewModel.uiState.value
        assertEquals(WatchZoneShapeMode.CUSTOM, state.shapeMode)
        assertEquals(triangle, state.polygonVertices)
    }

    @Test
    fun `editing an existing circle zone starts in circle mode with no vertices`() {
        val zone = aWatchZone()
        val viewModel = makeViewModel(SubscriptionTier.PERSONAL, editingZone = zone)

        val state = viewModel.uiState.value
        assertEquals(WatchZoneShapeMode.CIRCLE, state.shapeMode)
        assertTrue(state.polygonVertices.isEmpty())
    }

    @Test
    fun `tapping the first point of a refused shape again counts as a new failure`() {
        val viewModel = geocodedViewModel(SubscriptionTier.PRO)
        viewModel.selectShapeMode(WatchZoneShapeMode.CUSTOM)
        bowtie.forEach(viewModel::addPolygonVertex)
        viewModel.tapFirstPoint()
        val first = viewModel.uiState.value.failureCount

        viewModel.tapFirstPoint()

        assertEquals(DomainError.BoundarySelfIntersecting, viewModel.uiState.value.bannerError)
        assertEquals(first + 1, viewModel.uiState.value.failureCount)
    }

    @Test
    fun `saving a refused shape again counts as a new failure`() {
        val viewModel = geocodedViewModel(SubscriptionTier.PRO)
        viewModel.selectShapeMode(WatchZoneShapeMode.CUSTOM)
        bowtie.forEach(viewModel::addPolygonVertex)
        viewModel.save()
        val first = viewModel.uiState.value.failureCount

        viewModel.save()

        assertEquals(first + 1, viewModel.uiState.value.failureCount)
    }
}
