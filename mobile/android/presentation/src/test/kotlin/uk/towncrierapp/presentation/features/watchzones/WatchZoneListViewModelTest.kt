package uk.towncrierapp.presentation.features.watchzones

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.FakeWorkTagCatalogRepository
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

/**
 * `load()`/`deleteZone()` + at-quota gating surfaces — port of iOS
 * `WatchZoneListViewModelTests` (tc-z95t). The at-quota matrix is the
 * acceptance-critical part: Free at cap shows the inline upsell card AND the
 * badge; Personal at cap shows the badge only; anyone under cap shows
 * neither.
 */
@ExtendWith(MainDispatcherExtension::class)
class WatchZoneListViewModelTest {
    @Test
    fun `load replaces zones and clears a previous error`() {
        val repository = FakeWatchZoneRepository(mutableListOf(aWatchZone()))
        val viewModel =
            WatchZoneListViewModel(
                repository,
                MutableStateFlow(SubscriptionTier.PERSONAL),
                FakeWorkTagCatalogRepository(),
            )

        viewModel.load()

        val state = viewModel.uiState.value
        assertEquals(listOf(aWatchZone()), state.zones)
        assertFalse(state.isLoading)
        assertNull(state.error)
    }

    @Test
    fun `load failure surfaces the error and clears the loading flag`() {
        val repository = FakeWatchZoneRepository().apply { zonesFailWith = DomainError.NetworkUnavailable }
        val viewModel =
            WatchZoneListViewModel(repository, MutableStateFlow(SubscriptionTier.FREE), FakeWorkTagCatalogRepository())

        viewModel.load()

        val state = viewModel.uiState.value
        assertEquals(DomainError.NetworkUnavailable, state.error)
        assertFalse(state.isLoading)
    }

    @Test
    fun `load retries after a previous attempt failed`() {
        val repository = FakeWatchZoneRepository().apply { zonesFailWith = DomainError.NetworkUnavailable }
        val viewModel =
            WatchZoneListViewModel(repository, MutableStateFlow(SubscriptionTier.FREE), FakeWorkTagCatalogRepository())
        viewModel.load()
        assertEquals(1, repository.zonesCallCount)

        repository.zonesFailWith = null
        viewModel.load()

        assertEquals(2, repository.zonesCallCount)
        assertNull(viewModel.uiState.value.error)
    }

    @Test
    fun `free tier at quota shows the inline upsell card and the upgrade badge`() {
        val repository = FakeWatchZoneRepository(mutableListOf(aWatchZone()))
        val viewModel =
            WatchZoneListViewModel(repository, MutableStateFlow(SubscriptionTier.FREE), FakeWorkTagCatalogRepository())

        viewModel.load()

        val state = viewModel.uiState.value
        assertFalse(state.canAddZone)
        assertTrue(state.showUpgradeBadge)
        assertTrue(state.showsFreeTierUpsell)
    }

    @Test
    fun `personal tier at quota shows the badge only, never the inline upsell card`() {
        val zones =
            mutableListOf(
                aWatchZone(id = WatchZoneId("1")),
                aWatchZone(id = WatchZoneId("2")),
                aWatchZone(id = WatchZoneId("3")),
            )
        val repository = FakeWatchZoneRepository(zones)
        val viewModel =
            WatchZoneListViewModel(
                repository,
                MutableStateFlow(SubscriptionTier.PERSONAL),
                FakeWorkTagCatalogRepository(),
            )

        viewModel.load()

        val state = viewModel.uiState.value
        assertFalse(state.canAddZone)
        assertTrue(state.showUpgradeBadge)
        assertFalse(state.showsFreeTierUpsell)
    }

    @Test
    fun `under quota shows neither the badge nor the inline upsell card`() {
        val repository = FakeWatchZoneRepository()
        val viewModel =
            WatchZoneListViewModel(repository, MutableStateFlow(SubscriptionTier.FREE), FakeWorkTagCatalogRepository())

        viewModel.load()

        val state = viewModel.uiState.value
        assertTrue(state.canAddZone)
        assertFalse(state.showUpgradeBadge)
        assertFalse(state.showsFreeTierUpsell)
    }

    @Test
    fun `pro tier is never at quota regardless of zone count`() {
        val zones = (1..50).map { aWatchZone(id = WatchZoneId("$it")) }.toMutableList()
        val repository = FakeWatchZoneRepository(zones)
        val viewModel =
            WatchZoneListViewModel(repository, MutableStateFlow(SubscriptionTier.PRO), FakeWorkTagCatalogRepository())

        viewModel.load()

        val state = viewModel.uiState.value
        assertTrue(state.canAddZone)
        assertFalse(state.showUpgradeBadge)
        assertFalse(state.showsFreeTierUpsell)
    }

    @Test
    fun `deleteZone removes the zone from state on success`() {
        val zone = aWatchZone()
        val repository = FakeWatchZoneRepository(mutableListOf(zone))
        val viewModel =
            WatchZoneListViewModel(repository, MutableStateFlow(SubscriptionTier.PRO), FakeWorkTagCatalogRepository())
        viewModel.load()

        viewModel.requestDelete(zone)
        viewModel.confirmDelete()

        assertEquals(emptyList(), viewModel.uiState.value.zones)
        assertEquals(listOf(zone.id), repository.deleteCalls)
    }

    @Test
    fun `deleteZone failure surfaces the error and keeps the zone`() {
        val zone = aWatchZone()
        val repository =
            FakeWatchZoneRepository(mutableListOf(zone)).apply { deleteFailWith = DomainError.NetworkUnavailable }
        val viewModel =
            WatchZoneListViewModel(repository, MutableStateFlow(SubscriptionTier.PRO), FakeWorkTagCatalogRepository())
        viewModel.load()

        viewModel.requestDelete(zone)
        viewModel.confirmDelete()

        assertEquals(listOf(zone), viewModel.uiState.value.zones)
        assertEquals(DomainError.NetworkUnavailable, viewModel.uiState.value.error)
    }

    @Test
    fun `the add gate follows a tier that resolves after the list loaded`() {
        val tier = MutableStateFlow(SubscriptionTier.FREE)
        val viewModel =
            WatchZoneListViewModel(
                FakeWatchZoneRepository(mutableListOf(aWatchZone())),
                tier,
                FakeWorkTagCatalogRepository(),
            )
        viewModel.load()
        assertFalse(viewModel.uiState.value.canAddZone)

        tier.value = SubscriptionTier.PRO

        assertTrue(viewModel.uiState.value.canAddZone)
        assertFalse(viewModel.uiState.value.showsFreeTierUpsell)
    }

    @Test
    fun `asking to delete sends nothing until it is confirmed`() {
        val zone = aWatchZone()
        val repository = FakeWatchZoneRepository(mutableListOf(zone))
        val viewModel = loadedList(repository)

        viewModel.requestDelete(zone)

        assertEquals(zone, viewModel.uiState.value.pendingDelete)
        assertEquals(listOf(zone), viewModel.uiState.value.zones)
        assertTrue(repository.deleteCalls.isEmpty())
    }

    @Test
    fun `cancel leaves the zone and sends nothing`() {
        val zone = aWatchZone()
        val repository = FakeWatchZoneRepository(mutableListOf(zone))
        val viewModel = loadedList(repository)
        viewModel.requestDelete(zone)

        viewModel.cancelDelete()
        viewModel.confirmDelete()

        assertNull(viewModel.uiState.value.pendingDelete)
        assertEquals(listOf(zone), viewModel.uiState.value.zones)
        assertTrue(repository.deleteCalls.isEmpty())
    }

    @Test
    fun `one delete request goes out per zone however often the row asks`() {
        val zone = aWatchZone()
        val gate = CompletableDeferred<Unit>()
        val repository = FakeWatchZoneRepository(mutableListOf(zone)).apply { beforeDelete = { gate.await() } }
        val viewModel = loadedList(repository)

        viewModel.requestDelete(zone)
        viewModel.requestDelete(zone)
        viewModel.confirmDelete()
        viewModel.confirmDelete()
        // The server still lists the zone while the delete is in flight.
        viewModel.load()
        assertTrue(
            viewModel.uiState.value.zones
                .isEmpty(),
        )
        viewModel.requestDelete(zone)
        viewModel.confirmDelete()
        gate.complete(Unit)

        assertEquals(listOf(zone.id), repository.deleteCalls)
    }

    @Test
    fun `a refused delete puts the row back where it was`() {
        val zones = listOf("a", "b", "c").map { aWatchZone(id = WatchZoneId(it), name = it) }
        val repository =
            FakeWatchZoneRepository(zones.toMutableList()).apply { deleteFailWith = DomainError.NetworkUnavailable }
        val viewModel = loadedList(repository)

        viewModel.requestDelete(zones[1])
        viewModel.confirmDelete()

        assertEquals(zones, viewModel.uiState.value.zones)
    }

    @Test
    fun `the upsell sheet opens and closes`() {
        val viewModel = loadedList(FakeWatchZoneRepository())

        viewModel.showUpsell()
        assertTrue(viewModel.uiState.value.isUpsellShown)

        viewModel.dismissUpsell()
        assertFalse(viewModel.uiState.value.isUpsellShown)
    }

    private fun loadedList(repository: FakeWatchZoneRepository) =
        WatchZoneListViewModel(repository, MutableStateFlow(SubscriptionTier.PRO), FakeWorkTagCatalogRepository())
            .also { it.load() }
}
