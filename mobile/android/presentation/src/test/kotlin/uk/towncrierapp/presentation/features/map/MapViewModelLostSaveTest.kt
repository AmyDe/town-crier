package uk.towncrierapp.presentation.features.map

import kotlinx.coroutines.CompletableDeferred
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.applications.FakePlanningApplicationRepository
import uk.towncrierapp.domain.applications.FakeSavedApplicationRepository
import uk.towncrierapp.domain.applications.aPlanningApplication
import uk.towncrierapp.domain.applications.aPlanningApplicationId
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.map.FakeMapPreferencesStore
import uk.towncrierapp.domain.map.aSplittableMapCluster
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

/** A bookmark change that the server refuses after its sheet has closed. */
@ExtendWith(MainDispatcherExtension::class)
class MapViewModelLostSaveTest {
    private val application = aPlanningApplication(id = aPlanningApplicationId(name = "24/0001"))
    private val other = aPlanningApplication(id = aPlanningApplicationId(name = "24/0002"))
    private val saved = FakeSavedApplicationRepository()
    private val offline = DomainError.NetworkUnavailable
    private val sut by lazy {
        MapViewModel(
            FakePlanningApplicationRepository(),
            FakeWatchZoneRepository(),
            saved,
            FakeMapPreferencesStore(),
            framingGraceMillis = 0,
        )
    }

    private fun saveThenCloseBeforeItFails() {
        val answer = CompletableDeferred<Unit>()
        saved.beforeSave = { answer.await() }
        saved.saveFailWith = offline
        sut.selectFromStack(application)
        sut.toggleSaveSelectedApplication()
        sut.dismissSheet()
        answer.complete(Unit)
    }

    @Test
    fun `a save that fails after the sheet closed is reported on the map`() {
        saveThenCloseBeforeItFails()

        assertEquals(SaveFailure(application.id, wasSaved = false, offline), sut.uiState.value.closedSaveFailure)
    }

    @Test
    fun `a save that fails with its sheet open is reported there and not on the map`() {
        saved.saveFailWith = offline
        sut.selectFromStack(application)

        sut.toggleSaveSelectedApplication()

        assertEquals(offline, sut.uiState.value.saveError)
        assertNull(sut.uiState.value.closedSaveFailure)
    }

    @Test
    fun `retrying from the map makes the same change again`() {
        saveThenCloseBeforeItFails()
        saved.beforeSave = {}
        saved.saveFailWith = null

        sut.retryFailedSave()

        assertEquals(listOf(application.id, application.id), saved.saveCalls)
        assertNull(sut.uiState.value.closedSaveFailure)
    }

    @Test
    fun `a retry that fails again is reported again`() {
        saveThenCloseBeforeItFails()
        saved.beforeSave = {}

        sut.retryFailedSave()

        assertEquals(
            offline,
            sut.uiState.value.closedSaveFailure
                ?.error,
        )
    }

    @Test
    fun `opening a sheet or tapping the map takes the message away`() {
        saveThenCloseBeforeItFails()
        sut.selectFromStack(other)
        assertNull(sut.uiState.value.closedSaveFailure)

        saveThenCloseBeforeItFails()
        sut.onClusterTapped(aSplittableMapCluster())
        assertNull(sut.uiState.value.closedSaveFailure)

        saveThenCloseBeforeItFails()
        sut.selectZone(aWatchZone())
        assertNull(sut.uiState.value.closedSaveFailure)
    }
}
