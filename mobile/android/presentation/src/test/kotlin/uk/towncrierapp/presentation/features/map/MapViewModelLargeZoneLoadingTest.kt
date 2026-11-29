package uk.towncrierapp.presentation.features.map

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.advanceTimeBy
import kotlinx.coroutines.test.runCurrent
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.applications.FakePlanningApplicationRepository
import uk.towncrierapp.domain.applications.FakeSavedApplicationRepository
import uk.towncrierapp.domain.map.FakeMapPreferencesStore
import uk.towncrierapp.domain.map.aMapViewport
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertFalse
import kotlin.test.assertTrue

@OptIn(ExperimentalCoroutinesApi::class)
@ExtendWith(MainDispatcherExtension::class)
class MapViewModelLargeZoneLoadingTest {
    private val largeZone = aWatchZone(id = WatchZoneId("large"), radiusMetres = 5_000.0)
    private val smallZone = aWatchZone(id = WatchZoneId("small"), radiusMetres = 500.0)
    private val repository = FakePlanningApplicationRepository()

    private fun makeSut(vararg zones: WatchZone) =
        MapViewModel(
            repository,
            FakeWatchZoneRepository(zones.toMutableList()),
            FakeSavedApplicationRepository(),
            FakeMapPreferencesStore(),
        )

    private fun holdFetches(): CompletableDeferred<Unit> {
        val gate = CompletableDeferred<Unit>()
        repository.beforeFetchClusters = { gate.await() }
        return gate
    }

    private fun TestScope.advancePast(millis: Long) {
        advanceTimeBy(millis)
        runCurrent()
    }

    @Test
    fun `a large zone shows the loading message only once the first load passes 3 s`() =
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
    fun `the loading message clears when the first load ends`() =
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
    fun `a slow load of a small zone never shows the loading message`() =
        runTest {
            holdFetches()
            val sut = makeSut(smallZone)
            sut.load()

            advancePast(10_000)

            assertFalse(sut.uiState.value.showsLargeZoneLoadingMessage)
        }

    @Test
    fun `a slow switch to a large zone shows the message in place of the empty state`() =
        runTest {
            val sut = makeSut(smallZone, largeZone)
            sut.load()
            runCurrent()
            holdFetches()

            sut.selectZone(largeZone)
            advancePast(3_000)

            assertTrue(sut.uiState.value.showsLargeZoneLoadingMessage)
            assertFalse(sut.uiState.value.isEmpty)
        }

    @Test
    fun `a camera-idle refetch that replaces the zone switch keeps the same load running until it ends`() =
        runTest {
            val sut = makeSut(smallZone, largeZone)
            sut.load()
            runCurrent()
            val gate = holdFetches()
            sut.selectZone(largeZone)
            advancePast(1_000)

            sut.onCameraIdle(aMapViewport(), rawZoom = 12.0)
            advancePast(2_000)
            assertTrue(sut.uiState.value.showsLargeZoneLoadingMessage)

            gate.complete(Unit)
            runCurrent()
            assertFalse(sut.uiState.value.showsLargeZoneLoadingMessage)
        }

    @Test
    fun `switching to a small zone cancels the message of the large zone load`() =
        runTest {
            holdFetches()
            val sut = makeSut(largeZone, smallZone)
            sut.load()
            advancePast(3_000)

            sut.selectZone(smallZone)
            advancePast(10_000)

            assertFalse(sut.uiState.value.showsLargeZoneLoadingMessage)
        }

    @Test
    fun `the first load ending late does not clear the message of a newer zone switch`() =
        runTest {
            val firstLoad = CompletableDeferred<Unit>()
            val zoneSwitch = CompletableDeferred<Unit>()
            repository.beforeFetchClusters = { call ->
                if (call.zoneId == smallZone.id) firstLoad.await() else zoneSwitch.await()
            }
            val sut = makeSut(smallZone, largeZone)
            sut.load()
            sut.selectZone(largeZone)
            advancePast(3_000)

            firstLoad.complete(Unit)
            runCurrent()

            assertTrue(sut.uiState.value.showsLargeZoneLoadingMessage)
        }

    @Test
    fun `a slow pan of an already loaded large zone does not show the message`() =
        runTest {
            val sut = makeSut(largeZone)
            sut.load()
            runCurrent()
            holdFetches()

            sut.onCameraIdle(aMapViewport(), rawZoom = 12.0)
            advancePast(10_000)

            assertFalse(sut.uiState.value.showsLargeZoneLoadingMessage)
        }
}
