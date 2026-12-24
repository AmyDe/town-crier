package uk.towncrierapp.presentation.features.applicationlist

import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.applications.ApplicationFilter
import uk.towncrierapp.domain.applications.FakeApplicationListPreferencesStore
import uk.towncrierapp.domain.applications.FakeNotificationStateRepository
import uk.towncrierapp.domain.applications.FakePlanningApplicationRepository
import uk.towncrierapp.domain.applications.NotificationState
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.aLatestUnreadEvent
import uk.towncrierapp.domain.applications.aPlanningApplication
import uk.towncrierapp.domain.applications.aPlanningApplicationId
import uk.towncrierapp.domain.applications.anApplicationPage
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull
import kotlin.test.assertTrue

@ExtendWith(MainDispatcherExtension::class)
class ApplicationListViewModelUnreadTest {
    private val applications = FakePlanningApplicationRepository()
    private val notifications = FakeNotificationStateRepository()

    // Lazy, so that it is built once the main dispatcher has been swapped.
    private val sut by lazy {
        ApplicationListViewModel(
            applications,
            FakeWatchZoneRepository(mutableListOf(aWatchZone())),
            notifications,
            FakeApplicationListPreferencesStore(),
        )
    }

    private fun row(
        name: String,
        unread: Boolean,
    ): PlanningApplication =
        aPlanningApplication(
            id = aPlanningApplicationId(name = name),
            latestUnreadEvent = if (unread) aLatestUnreadEvent() else null,
        )

    private fun rows(vararg rows: PlanningApplication) {
        applications.applicationsResult = anApplicationPage(rows.toList())
    }

    private fun globalUnread(count: Int) {
        notifications.stateResult = NotificationState(lastReadAt = null, version = 1, totalUnreadCount = count)
    }

    @Test
    fun `the unread chip is offered only while a loaded row is unread`() {
        rows(row("1", unread = false))
        sut.load()
        assertFalse(sut.uiState.value.showsUnreadChip)

        rows(row("1", unread = true))
        sut.load()

        assertTrue(sut.uiState.value.showsUnreadChip)
    }

    @Test
    fun `tapping the selected unread chip goes back to all`() {
        rows(row("1", unread = true))
        sut.load()
        sut.selectFilter(ApplicationFilter.Unread)

        sut.selectFilter(ApplicationFilter.Unread)

        assertEquals(ApplicationFilter.All, sut.uiState.value.filter)
        assertEquals(ApplicationFilter.All, applications.applicationsCalls.last().filter)
    }

    @Test
    fun `mark all read is offered on the global count even when no loaded row is unread`() {
        globalUnread(3)
        rows(row("1", unread = false))

        sut.load()

        assertTrue(sut.uiState.value.canMarkAllRead)
    }

    @Test
    fun `mark all read is not offered when the server counts nothing unread`() {
        globalUnread(0)
        rows(row("1", unread = true))

        sut.load()

        assertFalse(sut.uiState.value.canMarkAllRead)
    }

    @Test
    fun `an unread count that cannot be read is not reported as an error`() {
        notifications.stateFailWith = DomainError.NetworkUnavailable
        rows(row("1", unread = false))

        sut.load()

        assertNull(sut.uiState.value.error)
        assertFalse(sut.uiState.value.canMarkAllRead)
    }

    @Test
    fun `reloading and refreshing read the global count again`() {
        globalUnread(0)
        sut.load()
        globalUnread(2)
        sut.load()
        assertEquals(2, sut.uiState.value.globalUnreadCount)

        globalUnread(5)
        sut.refresh()

        assertEquals(5, sut.uiState.value.globalUnreadCount)
    }

    @Test
    fun `mark all read clears the global count and reads the zone again`() {
        globalUnread(3)
        rows(row("1", unread = true))
        sut.load()
        rows(row("1", unread = false))

        sut.markAllRead()

        assertFalse(sut.uiState.value.canMarkAllRead)
        assertEquals(0, sut.uiState.value.unreadCount)
    }

    @Test
    fun `a failed mark all read keeps the count and rows, reports the error and reads nothing again`() {
        globalUnread(3)
        rows(row("1", unread = true))
        sut.load()
        notifications.markAllReadFailWith = DomainError.NetworkUnavailable
        val reads = applications.applicationsCalls.size
        val loaded = sut.uiState.value.applications
        rows(row("1", unread = false))

        sut.markAllRead()

        assertEquals(DomainError.NetworkUnavailable, sut.uiState.value.error)
        assertEquals(3, sut.uiState.value.globalUnreadCount)
        assertEquals(loaded, sut.uiState.value.applications)
        assertEquals(reads, applications.applicationsCalls.size)
    }

    @Test
    fun `opening an unread row takes one off the global count`() {
        globalUnread(1)
        val unread = row("1", unread = true)
        rows(unread, row("2", unread = true))
        sut.load()

        sut.markAsRead(unread)
        sut.markAsRead(row("2", unread = true))

        assertEquals(0, sut.uiState.value.globalUnreadCount)
    }
}
