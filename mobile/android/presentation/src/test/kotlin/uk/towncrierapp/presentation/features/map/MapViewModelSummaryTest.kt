package uk.towncrierapp.presentation.features.map

import kotlinx.coroutines.CompletableDeferred
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.applications.FakePlanningApplicationRepository
import uk.towncrierapp.domain.applications.FakeSavedApplicationRepository
import uk.towncrierapp.domain.applications.aPlanningApplication
import uk.towncrierapp.domain.applications.aPlanningApplicationId
import uk.towncrierapp.domain.applications.aSavedApplication
import uk.towncrierapp.domain.map.FakeMapPreferencesStore
import uk.towncrierapp.domain.map.aSingleMemberMapCluster
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** The summary sheet: what it hands to the detail screen, and its bookmark. */
@ExtendWith(MainDispatcherExtension::class)
class MapViewModelSummaryTest {
    private val saved = aPlanningApplication(id = aPlanningApplicationId(name = "24/0001"))
    private val unsaved = aPlanningApplication(id = aPlanningApplicationId(name = "24/0002"))
    private val savedRepository =
        FakeSavedApplicationRepository(stored = mutableListOf(aSavedApplication(applicationUid = saved.id)))
    private val planning = FakePlanningApplicationRepository()
    private val sut by lazy {
        MapViewModel(
            planning,
            FakeWatchZoneRepository(),
            savedRepository,
            FakeMapPreferencesStore(),
            framingGraceMillis = 0,
        )
    }

    @Test
    fun `asking for full details hands over the application and closes the summary`() {
        sut.selectFromStack(saved)

        assertEquals(saved, sut.takeSelectionForDetail())

        assertNull(sut.uiState.value.selectedApplication)
        assertNull(sut.takeSelectionForDetail())
    }

    @Test
    fun `a new selection never shows the previous application's bookmark`() {
        sut.selectFromStack(saved)
        sut.dismissSheet()
        savedRepository.beforeSavedApplications = { CompletableDeferred<Unit>().await() }

        sut.selectFromStack(unsaved)

        assertFalse(sut.uiState.value.isSelectedApplicationSaved)
    }

    @Test
    fun `a saved list that arrives after a tap on the bookmark does not undo it`() {
        val list = CompletableDeferred<Unit>()
        savedRepository.beforeSavedApplications = { list.await() }
        sut.selectFromStack(unsaved)

        sut.toggleSaveSelectedApplication()
        list.complete(Unit)

        assertTrue(sut.uiState.value.isSelectedApplicationSaved)
        assertEquals(listOf(unsaved.id), savedRepository.saveCalls)
    }

    @Test
    fun `a slow point read does not replace a later tap`() {
        val slow = CompletableDeferred<Unit>()
        planning.detailResults[saved.id.value] = saved
        planning.detailResults[unsaved.id.value] = unsaved
        var reads = 0
        planning.beforeDetail = { if (reads++ == 0) slow.await() }

        sut.onClusterTapped(aSingleMemberMapCluster(member = saved.id))
        sut.onClusterTapped(aSingleMemberMapCluster(member = unsaved.id))
        slow.complete(Unit)

        assertEquals(unsaved, sut.uiState.value.selectedApplication)
    }

    @Test
    fun `a slow point read does not open its summary once the sheet is closed`() {
        val slow = CompletableDeferred<Unit>()
        planning.beforeDetail = { slow.await() }
        sut.onClusterTapped(aSingleMemberMapCluster())

        sut.dismissSheet()
        slow.complete(Unit)

        assertNull(sut.uiState.value.selectedApplication)
    }
}
