package uk.towncrierapp.presentation.features.applicationlist

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.applications.FakeApplicationListPreferencesStore
import uk.towncrierapp.domain.applications.FakeNotificationStateRepository
import uk.towncrierapp.domain.applications.FakePlanningApplicationRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertFalse
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
@ExtendWith(MainDispatcherExtension::class)
class ApplicationListViewModelLargeZoneLoadingTest {
    private val largeZone = aWatchZone(id = WatchZoneId("large"), radiusMetres = 5_000.0)
    private val smallZone = aWatchZone(id = WatchZoneId("small"), radiusMetres = 500.0)
    private val repository = FakePlanningApplicationRepository()

    private fun makeSut(vararg zones: WatchZone) =
        ApplicationListViewModel(
            repository,
            FakeWatchZoneRepository(zones.toMutableList()),
            FakeNotificationStateRepository(),
            FakeApplicationListPreferencesStore(),
        )

    private fun holdFetches(): CompletableDeferred<Unit> {
        val gate = CompletableDeferred<Unit>()
        repository.beforeApplications = { gate.await() }
        return gate
    }

    private fun TestScope.advancePast(millis: Long) {
        advanceTimeBy(millis)
        runCurrent()
    }

    @Test
    fun `a large zone shows the loading message only once the load passes 3 s`() =
        runTest {
            holdFetches()
            val sut = makeSut(largeZone)
            sut.load()

            advancePast(2_999)
            assertFalse(sut.uiState.value.showsLargeZoneLoadingMessage)

            advancePast(1)
            assertTrue(sut.uiState.value.showsLargeZoneLoadingMessage)
        }

    @Test
    fun `the loading message clears when the load ends`() =
        runTest {
            val gate = holdFetches()
            val sut = makeSut(largeZone)
            sut.load()
            advancePast(3_000)

            gate.complete(Unit)
            runCurrent()

            assertFalse(sut.uiState.value.showsLargeZoneLoadingMessage)
        }

    @Test
    fun `the loading message clears when the load fails`() =
        runTest {
            val gate = holdFetches()
            repository.applicationsFailWith = DomainError.NetworkUnavailable
            val sut = makeSut(largeZone)
            sut.load()
            advancePast(3_000)

            gate.complete(Unit)
            runCurrent()

            assertFalse(sut.uiState.value.showsLargeZoneLoadingMessage)
        }

    @Test
    fun `a fast load of a large zone never shows the loading message`() =
        runTest {
            val sut = makeSut(largeZone)
            sut.load()

            advancePast(10_000)

            assertFalse(sut.uiState.value.showsLargeZoneLoadingMessage)
        }

    @Test
    fun `a slow load of a small zone never shows the loading message`() =
        runTest {
            holdFetches()
            val sut = makeSut(smallZone)
            sut.load()

            advancePast(10_000)

            assertFalse(sut.uiState.value.showsLargeZoneLoadingMessage)
        }

    @Test
    fun `switching zone restarts the 3 s delay for the new load`() =
        runTest {
            holdFetches()
            val otherLargeZone = aWatchZone(id = WatchZoneId("large-2"), radiusMetres = 6_000.0)
            val sut = makeSut(largeZone, otherLargeZone)
            sut.load()
            advancePast(2_000)

            sut.selectZone(otherLargeZone.id)
            advancePast(2_000)
            assertFalse(sut.uiState.value.showsLargeZoneLoadingMessage)

            advancePast(1_000)
            assertTrue(sut.uiState.value.showsLargeZoneLoadingMessage)
        }

    @Test
    fun `a refresh that cancels a slow fetch and then fails leaves no loading message`() =
        runTest {
            holdFetches()
            val zones = FakeWatchZoneRepository(mutableListOf(largeZone))
            val sut =
                ApplicationListViewModel(
                    repository,
                    zones,
                    FakeNotificationStateRepository(),
                    FakeApplicationListPreferencesStore(),
                )
            sut.load()
            advancePast(3_000)
            zones.zonesFailWith = DomainError.NetworkUnavailable

            sut.refresh()
            advancePast(10_000)

            assertFalse(sut.uiState.value.showsLargeZoneLoadingMessage)
        }
}
