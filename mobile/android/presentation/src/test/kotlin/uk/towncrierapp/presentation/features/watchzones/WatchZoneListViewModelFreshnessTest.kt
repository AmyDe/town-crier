package uk.towncrierapp.presentation.features.watchzones

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.applications.FakeApplicationListPreferencesStore
import uk.towncrierapp.domain.applications.FakeNotificationStateRepository
import uk.towncrierapp.domain.applications.FakePlanningApplicationRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.FakeWorkTagCatalogRepository
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.features.ScreenPhase
import uk.towncrierapp.presentation.features.applicationlist.ApplicationListViewModel
import kotlin.test.assertEquals

@ExtendWith(MainDispatcherExtension::class)
class WatchZoneListViewModelFreshnessTest {
    private val home = aWatchZone(id = WatchZoneId("wz-home"), name = "Home")
    private val office = aWatchZone(id = WatchZoneId("wz-office"), name = "Office")
    private val repository = FakeWatchZoneRepository(mutableListOf(home, office))

    private fun makeSut() =
        WatchZoneListViewModel(repository, MutableStateFlow(SubscriptionTier.PRO), FakeWorkTagCatalogRepository())

    @Test
    fun `a screen that has not loaded yet is loading, not empty`() {
        assertEquals(ScreenPhase.Loading, makeSut().uiState.value.phase)
    }

    @Test
    fun `an offline first load is an error rather than no zones`() {
        repository.zonesFailWith = DomainError.NetworkUnavailable
        val sut = makeSut()

        sut.load()

        assertEquals(ScreenPhase.Failed(DomainError.NetworkUnavailable), sut.uiState.value.phase)
    }

    @Test
    fun `each load fetches again, so a zone saved in the editor appears`() {
        val sut = makeSut()
        sut.load()
        val cottage = aWatchZone(id = WatchZoneId("wz-cottage"))
        repository.stored += cottage

        sut.load()

        assertEquals(listOf(home, office, cottage), sut.uiState.value.zones)
    }

    @Test
    fun `a deleted zone leaves the list at once`() {
        val sut = makeSut()
        sut.load()
        repository.beforeDelete = { CompletableDeferred<Unit>().await() }

        sut.requestDelete(home)
        sut.confirmDelete()

        assertEquals(listOf(office), sut.uiState.value.zones)
    }

    @Test
    fun `a failed delete shows its error and puts the zone back where it was`() {
        val sut = makeSut()
        sut.load()
        repository.deleteFailWith = DomainError.NetworkUnavailable

        sut.requestDelete(home)
        sut.confirmDelete()

        assertEquals(listOf(home, office), sut.uiState.value.zones)
        assertEquals(DomainError.NetworkUnavailable, sut.uiState.value.error)
        assertEquals(ScreenPhase.Content, sut.uiState.value.phase)
    }

    @Test
    fun `zones created and deleted here change the application chips on their next load`() {
        val zonesScreen = makeSut()
        val applicationsScreen =
            ApplicationListViewModel(
                FakePlanningApplicationRepository(),
                repository,
                FakeNotificationStateRepository(),
                FakeApplicationListPreferencesStore(),
            )
        applicationsScreen.load()
        zonesScreen.load()

        zonesScreen.requestDelete(home)
        zonesScreen.confirmDelete()
        applicationsScreen.load()

        assertEquals(listOf(office), applicationsScreen.uiState.value.zones)
    }

    @Test
    fun `reading an empty zone list again keeps the empty state on screen`() {
        val zones = FakeWatchZoneRepository()
        val sut = WatchZoneListViewModel(zones, MutableStateFlow(SubscriptionTier.FREE), FakeWorkTagCatalogRepository())
        sut.load()
        zones.beforeZones = { CompletableDeferred<Unit>().await() }

        sut.load()

        assertEquals(ScreenPhase.Empty, sut.uiState.value.phase)
    }
}
