package uk.towncrierapp.presentation.features.watchzones

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.FakePostcodeGeocoder
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.FakeWorkTagCatalogRepository
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WorkFilterUpdate
import uk.towncrierapp.domain.watchzones.aCoordinate
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

@ExtendWith(MainDispatcherExtension::class)
class WatchZoneEditorViewModelWorkTagTest {
    private val repository = FakeWatchZoneRepository()
    private val catalog = FakeWorkTagCatalogRepository()
    private val tier = MutableStateFlow(SubscriptionTier.PRO)

    private fun editor(editing: WatchZone? = null) =
        WatchZoneEditorViewModel(
            FakePostcodeGeocoder(Result.success(aCoordinate())),
            repository,
            tier,
            editing,
            catalogRepository = catalog,
        )

    private fun WatchZoneEditorViewModel.create() {
        updatePostcode("CB1 2AD")
        submitPostcode()
        save()
    }

    private fun WatchZoneEditorViewModel.on(event: WorkFilterEvent) = onWorkFilterEvent(event)

    private val WatchZoneEditorViewModel.filter get() = uiState.value.workFilter

    private val filtered = aWatchZone(workTags = listOf("tag_d"), workTagGroups = listOf("group_one"))

    @Test
    fun `a Pro row shows the summary once the catalog is loaded`() {
        assertEquals(
            WorkFilterSummary.Labels(listOf("Group One", "Delta works"), more = 0),
            editor(filtered).filter.summary,
        )
        assertEquals(WorkFilterRowValue.Summary(WorkFilterSummary.AllApplications), editor().filter.rowValue)
    }

    @Test
    fun `a summary of more than two names shows two and a count`() {
        val zone = aWatchZone(workTags = listOf("tag_c", "tag_d"), workTagGroups = listOf("group_one"))

        assertEquals(
            WorkFilterSummary.Labels(listOf("Group One", "Charlie works"), more = 1),
            editor(zone).filter.summary,
        )
    }

    @Test
    fun `a Pro row says Loading until the catalog arrives, and a tap does nothing`() {
        val gate = CompletableDeferred<Unit>()
        catalog.beforeCatalog = { gate.await() }
        val sut = editor()

        assertEquals(WorkFilterRowValue.Loading, sut.filter.rowValue)
        sut.on(WorkFilterEvent.RowClicked)

        assertFalse(sut.filter.isPickerShown)
        assertEquals(1, catalog.catalogCalls.size)
        gate.complete(Unit)
        assertEquals(WorkFilterRowValue.Summary(WorkFilterSummary.AllApplications), sut.filter.rowValue)
    }

    @Test
    fun `a failed catalog shows Unavailable, and a tap retries then opens the picker`() {
        catalog.failWith = DomainError.NetworkUnavailable
        val sut = editor()
        assertEquals(WorkFilterRowValue.Unavailable, sut.filter.rowValue)

        sut.on(WorkFilterEvent.RowClicked)
        assertFalse(sut.filter.isPickerShown)

        catalog.failWith = null
        sut.on(WorkFilterEvent.RowClicked)

        assertTrue(sut.filter.isPickerShown)
    }

    @Test
    fun `a tap on a loaded Pro row opens the picker, which closes again`() {
        val sut = editor()

        sut.on(WorkFilterEvent.RowClicked)
        assertTrue(sut.filter.isPickerShown)

        sut.on(WorkFilterEvent.PickerClosed)
        assertFalse(sut.filter.isPickerShown)
    }

    @Test
    fun `below Pro the row is locked, shows Pro and never opens the picker`() {
        listOf(SubscriptionTier.FREE, SubscriptionTier.PERSONAL).forEach { value ->
            tier.value = value
            val sut = editor()

            sut.on(WorkFilterEvent.RowClicked)

            assertTrue(sut.filter.isLocked)
            assertEquals(WorkFilterRowValue.Pro, sut.filter.rowValue)
            assertFalse(sut.filter.isPickerShown)
        }
    }

    @Test
    fun `a downgraded user sees the stored filter, as a count until the catalog loads`() {
        tier.value = SubscriptionTier.PERSONAL
        catalog.failWith = DomainError.NetworkUnavailable

        val sut = editor(filtered)

        assertEquals(WorkFilterRowValue.Summary(WorkFilterSummary.Picked(2)), sut.filter.rowValue)
        assertTrue(sut.filter.hasStoredFilter)
    }

    @Test
    fun `creating as Pro with a selection sends sorted keys the catalog knows`() {
        val sut = editor()
        sut.on(WorkFilterEvent.TagToggled("tag_d"))
        sut.on(WorkFilterEvent.TagToggled("tag_c"))
        sut.on(WorkFilterEvent.TagToggled("gone"))
        sut.on(WorkFilterEvent.GroupToggled("group_one"))

        sut.create()

        val sent = repository.createCalls.single()
        assertEquals(listOf("tag_c", "tag_d"), sent.workTags)
        assertEquals(listOf("group_one"), sent.workTagGroups)
    }

    @Test
    fun `creating below Pro never sends filter keys`() {
        val sut = editor()
        sut.on(WorkFilterEvent.TagToggled("tag_a"))
        tier.value = SubscriptionTier.PERSONAL

        sut.create()

        assertEquals(emptyList(), repository.createCalls.single().workTags)
        assertEquals(emptyList(), repository.createCalls.single().workTagGroups)
    }

    @Test
    fun `without a catalog the keys go unfiltered`() {
        catalog.failWith = DomainError.NetworkUnavailable
        val sut = editor(filtered)

        sut.on(WorkFilterEvent.TagToggled("zz_new"))
        sut.save()

        assertEquals(
            WorkFilterUpdate.Set(listOf("tag_d", "zz_new"), listOf("group_one")),
            repository.workFilterCalls.single(),
        )
    }

    @Test
    fun `renaming a zone leaves its filter alone, unknown keys included`() {
        val sut = editor(aWatchZone(workTags = listOf("from_the_future"), workTagGroups = listOf("group_one")))

        sut.updateName("Office")
        sut.save()

        assertEquals(WorkFilterUpdate.Unchanged, repository.workFilterCalls.single())
        assertEquals(listOf("from_the_future"), repository.updateCalls.single().workTags)
    }

    @Test
    fun `a downgraded user can rename a filtered zone`() {
        tier.value = SubscriptionTier.FREE
        val sut = editor(filtered)

        sut.updateName("Office")
        sut.save()

        assertEquals(WorkFilterUpdate.Unchanged, repository.workFilterCalls.single())
    }

    @Test
    fun `a change to the selection replaces the filter with known keys`() {
        val sut = editor(aWatchZone(workTags = listOf("from_the_future", "tag_d")))

        sut.on(WorkFilterEvent.GroupToggled("group_two"))
        sut.save()

        assertEquals(
            WorkFilterUpdate.Set(listOf("tag_d"), listOf("group_two")),
            repository.workFilterCalls.single(),
        )
        assertEquals(listOf("tag_d"), repository.updateCalls.single().workTags)
    }

    @Test
    fun `clearing the selection sends empty lists`() {
        val sut = editor(filtered)

        sut.on(WorkFilterEvent.Cleared)
        sut.save()

        assertEquals(WorkFilterUpdate.Set(emptyList(), emptyList()), repository.workFilterCalls.single())
    }

    @Test
    fun `the same selection ticked again in another order is not a change`() {
        val sut = editor(aWatchZone(workTags = listOf("tag_d", "tag_a")))

        sut.on(WorkFilterEvent.TagToggled("tag_d"))
        sut.on(WorkFilterEvent.TagToggled("tag_d"))
        sut.save()

        assertEquals(WorkFilterUpdate.Unchanged, repository.workFilterCalls.single())
    }

    @Test
    fun `out of date keys keep the editor open and fetch the catalog again, past the cache`() {
        repository.updateFailWith = DomainError.WorkTagsOutOfDate
        val sut = editor(filtered)
        sut.on(WorkFilterEvent.Cleared)

        sut.save()

        assertEquals(DomainError.WorkTagsOutOfDate, sut.uiState.value.error)
        assertFalse(sut.uiState.value.saveCompleted)
        assertEquals(listOf(false, true), catalog.catalogCalls)
    }

    @Test
    fun `a filter change can be lost, and undoing it cannot`() {
        val sut = editor(filtered)
        assertFalse(sut.uiState.value.hasUnsavedChanges)

        sut.on(WorkFilterEvent.TagToggled("tag_c"))
        assertTrue(sut.uiState.value.hasUnsavedChanges)

        sut.on(WorkFilterEvent.TagToggled("tag_c"))
        assertFalse(sut.uiState.value.hasUnsavedChanges)
    }
}
