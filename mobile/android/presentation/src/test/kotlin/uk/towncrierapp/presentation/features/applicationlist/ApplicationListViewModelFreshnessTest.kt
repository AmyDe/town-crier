package uk.towncrierapp.presentation.features.applicationlist

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.awaitCancellation
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.applications.ApplicationFilter
import uk.towncrierapp.domain.applications.ApplicationListPreferencesStore
import uk.towncrierapp.domain.applications.ApplicationSortOrder
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.FakeApplicationListPreferencesStore
import uk.towncrierapp.domain.applications.FakeNotificationStateRepository
import uk.towncrierapp.domain.applications.FakePlanningApplicationRepository
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.aPlanningApplication
import uk.towncrierapp.domain.applications.aPlanningApplicationId
import uk.towncrierapp.domain.applications.anApplicationPage
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.domain.watchzones.aCoordinate
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import uk.towncrierapp.presentation.features.ScreenPhase
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

/** Load state, reload on appearance and pagination. */
@ExtendWith(MainDispatcherExtension::class)
class ApplicationListViewModelFreshnessTest {
    private val home = aWatchZone(id = WatchZoneId("wz-home"), name = "Home")
    private val office = aWatchZone(id = WatchZoneId("wz-office"), name = "Office")
    private val zones = FakeWatchZoneRepository(mutableListOf(home, office))
    private val applications = FakePlanningApplicationRepository()

    private fun makeSut() =
        ApplicationListViewModel(
            applications,
            zones,
            FakeNotificationStateRepository(),
            FakeApplicationListPreferencesStore(),
        )

    private fun row(
        name: String,
        authority: String = "42",
        description: String = "Extension",
    ) = aPlanningApplication(id = aPlanningApplicationId(authority, name), description = description)

    private fun page(
        vararg rows: PlanningApplication,
        next: String? = null,
    ) = anApplicationPage(rows.toList(), next)

    private val ApplicationListViewModel.names get() = uiState.value.applications.map { it.id.value }

    @Test
    fun `a screen that has not loaded yet is loading, not empty`() {
        assertEquals(ScreenPhase.Loading, makeSut().uiState.value.phase)
    }

    @Test
    fun `an offline first load is an error that can be retried`() {
        zones.zonesFailWith = DomainError.NetworkUnavailable
        val sut = makeSut()

        sut.load()

        assertEquals(ScreenPhase.Failed(DomainError.NetworkUnavailable), sut.uiState.value.phase)
    }

    @Test
    fun `a first page that fails is an error rather than an empty list`() {
        applications.applicationsFailWith = DomainError.NetworkUnavailable
        val sut = makeSut()

        sut.load()

        assertEquals(ScreenPhase.Failed(DomainError.NetworkUnavailable), sut.uiState.value.phase)
    }

    @Test
    fun `switching zone or filter shows loading, never empty`() {
        applications.applicationsResult = page(row("1"))
        val sut = makeSut()
        sut.load()
        applications.beforeApplications = { CompletableDeferred<Unit>().await() }

        sut.selectZone(office.id)
        assertEquals(ScreenPhase.Loading, sut.uiState.value.phase)

        sut.selectFilter(ApplicationFilter.Unread)
        assertEquals(ScreenPhase.Loading, sut.uiState.value.phase)
    }

    @Test
    fun `switching zone clears the status filter`() {
        val sut = makeSut()
        sut.load()
        sut.selectFilter(ApplicationFilter.Status(ApplicationStatus.Permitted))

        sut.selectZone(office.id)

        assertEquals(ApplicationFilter.All, sut.uiState.value.filter)
        assertEquals(ApplicationFilter.All, applications.applicationsCalls.last().filter)
    }

    @Test
    fun `a reload keeps the rows on screen while it runs`() {
        applications.applicationsResult = page(row("1"))
        val sut = makeSut()
        sut.load()
        applications.beforeApplications = { CompletableDeferred<Unit>().await() }

        sut.load()

        assertEquals(ScreenPhase.Content, sut.uiState.value.phase)
        assertEquals(listOf("42/1"), sut.names)
    }

    @Test
    fun `a failed reload keeps the rows and reports the error beside them`() {
        applications.applicationsResult = page(row("1"))
        val sut = makeSut()
        sut.load()
        zones.zonesFailWith = DomainError.NetworkUnavailable

        sut.load()

        assertEquals(ScreenPhase.Content, sut.uiState.value.phase)
        assertEquals(DomainError.NetworkUnavailable, sut.uiState.value.error)
    }

    @Test
    fun `a sort picked while the zones load is not replaced by the stored one`() {
        val stored = FakeApplicationListPreferencesStore(storedSort = ApplicationSortOrder.OLDEST)
        val slowToWrite =
            object : ApplicationListPreferencesStore by stored {
                override suspend fun writeSort(sort: ApplicationSortOrder) = awaitCancellation()
            }
        val gate = CompletableDeferred<Unit>()
        zones.beforeZones = { gate.await() }
        val sut =
            ApplicationListViewModel(
                applications,
                zones,
                FakeNotificationStateRepository(),
                slowToWrite,
            )
        sut.load()

        sut.selectSort(ApplicationSortOrder.NEWEST)
        gate.complete(Unit)
        sut.load()

        assertEquals(ApplicationSortOrder.NEWEST, sut.uiState.value.sort)
        assertEquals(List(2) { ApplicationSortOrder.NEWEST }, applications.applicationsCalls.map { it.sort })
    }

    @Test
    fun `a sort picked while the stored sort is being read is not replaced by it`() {
        val gate = CompletableDeferred<Unit>()
        val slowToRead =
            object : ApplicationListPreferencesStore by FakeApplicationListPreferencesStore() {
                override suspend fun readSort(): ApplicationSortOrder {
                    gate.await()
                    return ApplicationSortOrder.OLDEST
                }
            }
        val sut =
            ApplicationListViewModel(
                applications,
                zones,
                FakeNotificationStateRepository(),
                slowToRead,
            )
        sut.load()

        sut.selectSort(ApplicationSortOrder.NEWEST)
        gate.complete(Unit)

        assertEquals(ApplicationSortOrder.NEWEST, sut.uiState.value.sort)
        assertEquals(ApplicationSortOrder.NEWEST, applications.applicationsCalls.last().sort)
    }

    @Test
    fun `choosing a sort or filter with no zone stays empty`() {
        zones.stored = mutableListOf()
        val sut = makeSut()
        sut.load()

        sut.selectSort(ApplicationSortOrder.NEWEST)
        assertEquals(ScreenPhase.Empty, sut.uiState.value.phase)

        sut.selectFilter(ApplicationFilter.Unread)
        assertEquals(ScreenPhase.Empty, sut.uiState.value.phase)
        assertEquals(ApplicationSortOrder.NEWEST, sut.uiState.value.sort)
        assertEquals(ApplicationFilter.Unread, sut.uiState.value.filter)
    }

    @Test
    fun `choosing a sort after a failed first load keeps the error`() {
        zones.zonesFailWith = DomainError.NetworkUnavailable
        val sut = makeSut()
        sut.load()

        sut.selectSort(ApplicationSortOrder.NEWEST)

        assertEquals(ScreenPhase.Failed(DomainError.NetworkUnavailable), sut.uiState.value.phase)
    }

    @Test
    fun `a selection made while the first zones load leaves the screen loading`() {
        zones.beforeZones = { CompletableDeferred<Unit>().await() }
        val sut = makeSut()
        sut.load()

        sut.selectSort(ApplicationSortOrder.NEWEST)

        assertEquals(ScreenPhase.Loading, sut.uiState.value.phase)
    }

    @Test
    fun `a reload that finds no zone ends the loading of a selection made during it`() {
        applications.applicationsResult = page(row("1"))
        val sut = makeSut()
        sut.load()
        val gate = CompletableDeferred<Unit>()
        zones.beforeZones = { gate.await() }
        sut.load()
        applications.beforeApplications = { CompletableDeferred<Unit>().await() }
        sut.selectFilter(ApplicationFilter.Unread)

        zones.stored = mutableListOf()
        gate.complete(Unit)

        assertEquals(ScreenPhase.Empty, sut.uiState.value.phase)
    }

    @Test
    fun `a zone created elsewhere appears on the next load`() {
        zones.stored = mutableListOf(home)
        val sut = makeSut()
        sut.load()

        zones.stored += office
        sut.load()

        assertEquals(listOf(home, office), sut.uiState.value.zones)
    }

    @Test
    fun `an edited zone is refreshed and stays selected`() {
        val sut = makeSut()
        sut.load()
        sut.selectZone(office.id)
        val moved = aWatchZone(id = office.id, name = "New office", centre = aCoordinate(latitude = 53.0))

        zones.stored = mutableListOf(home, moved)
        sut.load()

        assertEquals(office.id, sut.uiState.value.selectedZoneId)
        assertEquals(listOf(home, moved), sut.uiState.value.zones)
    }

    @Test
    fun `deleting the selected zone falls back to another and drops its rows`() {
        applications.applicationsResult = page(row("1"))
        val sut = makeSut()
        sut.load()
        sut.selectFilter(ApplicationFilter.Unread)
        zones.stored = mutableListOf(office)
        applications.beforeApplications = { CompletableDeferred<Unit>().await() }

        sut.load()

        assertEquals(office.id, sut.uiState.value.selectedZoneId)
        assertEquals(ApplicationFilter.All, sut.uiState.value.filter)
        assertEquals(ScreenPhase.Loading, sut.uiState.value.phase)
    }

    @Test
    fun `deleting every zone leaves no rows behind`() {
        applications.applicationsResult = page(row("1"))
        val sut = makeSut()
        sut.load()
        zones.stored = mutableListOf()

        sut.load()

        assertEquals(ScreenPhase.Empty, sut.uiState.value.phase)
        assertEquals(emptyList(), sut.uiState.value.zones)
        assertNull(sut.uiState.value.selectedZoneId)
    }

    @Test
    fun `a second load while one is in flight does not fetch again`() {
        val gate = CompletableDeferred<Unit>()
        applications.beforeApplications = { gate.await() }
        val sut = makeSut()
        sut.load()

        sut.load()

        assertEquals(1, zones.zonesCallCount)
        assertEquals(1, applications.applicationsCalls.size)
        gate.complete(Unit)
        sut.load()
        assertEquals(2, applications.applicationsCalls.size)
    }

    @Test
    fun `an unchanged first page keeps the later pages and the cursor`() {
        applications.applicationsResult = page(row("1"), row("2"), next = "c2")
        val sut = makeSut()
        sut.load()
        applications.applicationsResult = page(row("3"), next = "c3")
        sut.onItemVisible(1)
        applications.applicationsResult = page(row("1", description = "Changed"), row("2"), next = "c2-again")

        sut.load()

        assertEquals(listOf("42/1", "42/2", "42/3"), sut.names)
        assertEquals(
            "Changed",
            sut.uiState.value.applications
                .first()
                .description,
        )
        assertEquals("c3", sut.uiState.value.nextCursor)
    }

    @Test
    fun `a changed first page replaces what was loaded`() {
        applications.applicationsResult = page(row("1"), next = "c2")
        val sut = makeSut()
        sut.load()
        applications.applicationsResult = page(row("2"), next = "c3")
        sut.onItemVisible(0)
        applications.applicationsResult = page(row("9"), next = "c9")

        sut.load()

        assertEquals(listOf("42/9"), sut.names)
        assertEquals("c9", sut.uiState.value.nextCursor)
    }

    @Test
    fun `pull to refresh replaces every page with a fresh first page`() {
        applications.applicationsResult = page(row("1"), next = "c2")
        val sut = makeSut()
        sut.load()
        applications.applicationsResult = page(row("2"))
        sut.onItemVisible(0)
        applications.applicationsResult = page(row("1"), next = "c2")
        val gate = CompletableDeferred<Unit>()
        applications.beforeApplications = { gate.await() }

        sut.refresh()
        assertTrue(sut.uiState.value.isRefreshing)
        gate.complete(Unit)

        assertFalse(sut.uiState.value.isRefreshing)
        assertEquals(listOf("42/1"), sut.names)
    }

    @Test
    fun `an application repeated across pages makes one row`() {
        applications.applicationsResult = page(row("1"), row("2"), row("2"), next = "c2")
        val sut = makeSut()
        sut.load()
        applications.applicationsResult = page(row("2"), row("3"), row("3"))

        sut.onItemVisible(1)

        assertEquals(listOf("42/1", "42/2", "42/3"), sut.names)
    }

    @Test
    fun `the same name under two authorities is two applications`() {
        applications.applicationsResult = page(row("1", authority = "42"), next = "c2")
        val sut = makeSut()
        sut.load()
        applications.applicationsResult = page(row("1", authority = "43"))

        sut.onItemVisible(0)

        assertEquals(listOf("42/1", "43/1"), sut.names)
    }

    @Test
    fun `a failed next page keeps the rows and waits for a retry`() {
        applications.applicationsResult = page(row("1"), next = "c2")
        val sut = makeSut()
        sut.load()
        applications.applicationsFailWith = DomainError.NetworkUnavailable
        sut.onItemVisible(0)
        sut.onItemVisible(0)

        assertEquals(listOf("42/1"), sut.names)
        assertEquals(DomainError.NetworkUnavailable, sut.uiState.value.nextPageError)
        assertNull(sut.uiState.value.error)
        assertEquals(2, applications.applicationsCalls.size)

        applications.applicationsFailWith = null
        applications.applicationsResult = page(row("2"))
        sut.retryNextPage()

        assertEquals(listOf("42/1", "42/2"), sut.names)
        assertNull(sut.uiState.value.nextPageError)
        assertEquals("c2", applications.applicationsCalls.last().cursor)
    }

    @Test
    fun `choosing the filter already chosen does not refetch`() {
        val sut = makeSut()
        sut.load()

        sut.selectFilter(ApplicationFilter.All)

        assertEquals(1, applications.applicationsCalls.size)
    }

    @Test
    fun `a failed mark all read reports the error beside the rows`() {
        applications.applicationsResult = page(row("1"))
        val notifications = FakeNotificationStateRepository()
        val sut =
            ApplicationListViewModel(
                applications,
                zones,
                notifications,
                FakeApplicationListPreferencesStore(),
            )
        sut.load()
        notifications.markAllReadFailWith = DomainError.NetworkUnavailable

        sut.markAllRead()

        assertEquals(ScreenPhase.Content, sut.uiState.value.phase)
        assertEquals(DomainError.NetworkUnavailable, sut.uiState.value.error)
    }

    @Test
    fun `tapping a row already read sends nothing`() {
        val notifications = FakeNotificationStateRepository()
        val sut =
            ApplicationListViewModel(
                applications,
                zones,
                notifications,
                FakeApplicationListPreferencesStore(),
            )

        sut.markAsRead(row("1"))

        assertEquals(0, notifications.markReadCalls.size)
    }

    @Test
    fun `pull to refresh on an empty list keeps the empty state`() {
        val sut = makeSut()
        sut.load()
        val gate = CompletableDeferred<Unit>()
        applications.beforeApplications = { gate.await() }

        sut.refresh()

        assertEquals(ScreenPhase.Empty, sut.uiState.value.phase)
        assertTrue(sut.uiState.value.isRefreshing)
    }

    @Test
    fun `a filter with no matches does not claim that the zone has nothing yet`() {
        val sut = makeSut()
        sut.load()
        assertEquals(ApplicationListEmptyState.NoApplications, sut.uiState.value.emptyState)

        sut.selectFilter(ApplicationFilter.Unread)

        assertEquals(ApplicationListEmptyState.NoMatches, sut.uiState.value.emptyState)
    }

    @Test
    fun `with no watch zone the empty list asks for one`() {
        zones.stored.clear()
        val sut = makeSut()

        sut.load()

        assertEquals(ApplicationListEmptyState.NoZones, sut.uiState.value.emptyState)
    }
}
