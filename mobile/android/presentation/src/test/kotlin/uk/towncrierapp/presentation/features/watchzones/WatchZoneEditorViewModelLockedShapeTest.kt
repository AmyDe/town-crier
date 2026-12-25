package uk.towncrierapp.presentation.features.watchzones

import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.FakePostcodeGeocoder
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.FakeWorkTagCatalogRepository
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneBoundary
import uk.towncrierapp.domain.watchzones.WatchZoneBoundaryResult
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

/** A stored custom shape must reach the server unchanged, whatever the user's tier is or becomes. */
@ExtendWith(MainDispatcherExtension::class)
class WatchZoneEditorViewModelLockedShapeTest {
    private val points =
        listOf(
            Coordinate(52.204, 0.118),
            Coordinate(52.204, 0.126),
            Coordinate(52.209, 0.126),
            Coordinate(52.209, 0.118),
        )
    private val boundary = (WatchZoneBoundary.of(points) as WatchZoneBoundaryResult.Valid).boundary

    // A centre and radius that differ from what the app would calculate, as the server's can.
    private val zone =
        aWatchZone(
            name = "Field",
            centre = Coordinate(52.2066, 0.1221),
            radiusMetres = 12_345.0,
            boundary = boundary,
        )
    private val repository = FakeWatchZoneRepository(mutableListOf(zone))

    private fun editor(tier: MutableStateFlow<SubscriptionTier>) =
        WatchZoneEditorViewModel(
            FakePostcodeGeocoder(),
            repository,
            tier,
            editingZone = zone,
            catalogRepository = FakeWorkTagCatalogRepository(),
        )

    private fun editor(tier: SubscriptionTier) = editor(MutableStateFlow(tier))

    private fun saved(): WatchZone = repository.updateCalls.single()

    @Test
    fun `an untouched custom shape is saved with the same boundary on every tier`() {
        SubscriptionTier.entries.forEach { tier ->
            repository.updateCalls.clear()

            editor(tier).save()

            assertEquals(boundary, saved().boundary, "boundary on $tier")
        }
    }

    @Test
    fun `only a tier without custom shapes sees the shape locked`() {
        assertTrue(editor(SubscriptionTier.FREE).uiState.value.isShapeLocked)
        assertFalse(editor(SubscriptionTier.PERSONAL).uiState.value.isShapeLocked)
        assertFalse(editor(SubscriptionTier.PRO).uiState.value.isShapeLocked)
    }

    @Test
    fun `a locked shape keeps its stored centre and radius, with a new name and new alert choices`() {
        val viewModel = editor(SubscriptionTier.FREE)
        viewModel.updateName("Top field")
        viewModel.updatePushEnabled(false)
        viewModel.updateEmailInstantEnabled(false)
        assertTrue(viewModel.uiState.value.isSaveEnabled)

        viewModel.save()

        assertEquals(
            zone.copy(name = "Top field", pushEnabled = false, emailInstantEnabled = false),
            saved(),
        )
    }

    @Test
    fun `a locked shape ignores every drawing action`() {
        val viewModel = editor(SubscriptionTier.FREE)
        listOf(
            WatchZoneShapeEvent.ModeSelected(WatchZoneShapeMode.CIRCLE),
            WatchZoneShapeEvent.VertexAdded(Coordinate(52.3, 0.2)),
            WatchZoneShapeEvent.VertexMoved(0, Coordinate(52.3, 0.2)),
            WatchZoneShapeEvent.UndoRequested,
        ).forEach(viewModel::onShapeEvent)

        viewModel.save()

        assertEquals(boundary, saved().boundary)
        assertEquals(points, viewModel.uiState.value.polygonVertices)
    }

    @Test
    fun `a downgrade while the editor is open restores the stored shape`() {
        val tier = MutableStateFlow(SubscriptionTier.PRO)
        val viewModel = editor(tier)
        viewModel.onShapeEvent(WatchZoneShapeEvent.UndoRequested)
        viewModel.onShapeEvent(WatchZoneShapeEvent.UndoRequested)
        viewModel.onShapeEvent(WatchZoneShapeEvent.ModeSelected(WatchZoneShapeMode.CIRCLE))

        tier.value = SubscriptionTier.FREE

        assertEquals(WatchZoneShapeMode.CUSTOM, viewModel.uiState.value.shapeMode)
        assertEquals(points, viewModel.uiState.value.polygonVertices)
        viewModel.save()
        assertEquals(boundary, saved().boundary)
    }

    @Test
    fun `a tier that resolves after the editor opens unlocks the stored shape`() {
        val tier = MutableStateFlow(SubscriptionTier.FREE)
        val viewModel = editor(tier)

        tier.value = SubscriptionTier.PERSONAL

        assertFalse(viewModel.uiState.value.isShapeLocked)
        assertEquals(points, viewModel.uiState.value.polygonVertices)
    }

    @Test
    fun `a new shape drawn before a downgrade is saved as a circle`() {
        val tier = MutableStateFlow(SubscriptionTier.PRO)
        val viewModel =
            WatchZoneEditorViewModel(
                FakePostcodeGeocoder(),
                repository,
                tier,
                catalogRepository = FakeWorkTagCatalogRepository(),
            )
        viewModel.updatePostcode("CB1 2AD")
        viewModel.submitPostcode()
        viewModel.onShapeEvent(WatchZoneShapeEvent.ModeSelected(WatchZoneShapeMode.CUSTOM))
        points.forEach { viewModel.onShapeEvent(WatchZoneShapeEvent.VertexAdded(it)) }

        tier.value = SubscriptionTier.FREE
        viewModel.save()

        assertEquals(null, repository.createCalls.single().boundary)
    }
}
