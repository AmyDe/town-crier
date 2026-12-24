package uk.towncrierapp.presentation.features.watchzones

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.FakeWorkTagCatalogRepository
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertNull

@ExtendWith(MainDispatcherExtension::class)
class WatchZoneListViewModelWorkTagTest {
    private val zone = aWatchZone(workTags = listOf("tag_d"), workTagGroups = listOf("group_one"))
    private val zones = FakeWatchZoneRepository(mutableListOf(zone))
    private val catalog = FakeWorkTagCatalogRepository()
    private val tier = MutableStateFlow(SubscriptionTier.PRO)

    private fun loaded() = WatchZoneListViewModel(zones, tier, catalog).apply { load() }

    private val names = WorkFilterSummary.Labels(listOf("Group One", "Delta works"), more = 0)

    @Test
    fun `a zone without a filter has no line`() {
        assertNull(loaded().uiState.value.tradeFilterLine(aWatchZone()))
    }

    @Test
    fun `a filtered zone shows its summary`() {
        assertEquals(TradeFilterLine(names, isOff = false), loaded().uiState.value.tradeFilterLine(zone))
    }

    @Test
    fun `the line is marked off below Pro, and follows the tier`() {
        val sut = loaded()

        tier.value = SubscriptionTier.PERSONAL

        assertEquals(TradeFilterLine(names, isOff = true), sut.uiState.value.tradeFilterLine(zone))
    }

    @Test
    fun `without a catalog the line counts the picks, and the zones still show`() {
        catalog.failWith = DomainError.NetworkUnavailable

        val state = loaded().uiState.value

        assertEquals(listOf(zone), state.zones)
        assertNull(state.error)
        assertEquals(TradeFilterLine(WorkFilterSummary.Picked(2), isOff = false), state.tradeFilterLine(zone))
    }

    @Test
    fun `a slow catalog does not hold back the zones`() {
        val gate = CompletableDeferred<Unit>()
        catalog.beforeCatalog = { gate.await() }

        val sut = loaded()
        assertEquals(listOf(zone), sut.uiState.value.zones)

        gate.complete(Unit)
        assertEquals(TradeFilterLine(names, isOff = false), sut.uiState.value.tradeFilterLine(zone))
    }
}
