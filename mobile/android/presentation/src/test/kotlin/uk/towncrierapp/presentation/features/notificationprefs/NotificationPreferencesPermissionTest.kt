package uk.towncrierapp.presentation.features.notificationprefs

import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.notifications.FakeNotificationPermission
import uk.towncrierapp.domain.notifications.NotificationPermissionStatus
import uk.towncrierapp.domain.profile.FakeUserProfileRepository
import uk.towncrierapp.domain.watchzones.FakeWatchZoneRepository
import uk.towncrierapp.domain.watchzones.aWatchZone
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertNull

@ExtendWith(MainDispatcherExtension::class)
class NotificationPreferencesPermissionTest {
    private val profiles = FakeUserProfileRepository()
    private val zones = FakeWatchZoneRepository()
    private val permission = FakeNotificationPermission(NotificationPermissionStatus.NOT_DETERMINED)

    private fun makeSut() = NotificationPreferencesViewModel(profiles, zones, permission) { true }

    @Test
    fun `load shows the permission status and the number of watch zones`() {
        zones.stored = mutableListOf(aWatchZone(), aWatchZone())
        val sut = makeSut()

        sut.load()

        assertEquals(NotificationPermissionStatus.NOT_DETERMINED, sut.uiState.value.permission)
        assertEquals(2, sut.uiState.value.zoneCount)
        assertFalse(sut.uiState.value.isCountingZones)
    }

    @Test
    fun `a failed zone count shows no number and no spinner`() {
        zones.zonesFailWith = DomainError.NetworkUnavailable
        val sut = makeSut()

        sut.load()

        assertNull(sut.uiState.value.zoneCount)
        assertFalse(sut.uiState.value.isCountingZones)
    }

    @Test
    fun `the permission status is shown even when the preferences cannot be read`() {
        profiles.fetchProfileResult = Result.failure(DomainError.NetworkUnavailable)
        val sut = makeSut()

        sut.load()

        assertEquals(NotificationPermissionStatus.NOT_DETERMINED, sut.uiState.value.permission)
    }

    @Test
    fun `after the system dialog the request is recorded and the status read again`() {
        val sut = makeSut()
        sut.load()
        permission.current = NotificationPermissionStatus.DENIED

        sut.onPermissionRequested()

        assertEquals(1, permission.recordRequestCalls.size)
        assertEquals(NotificationPermissionStatus.DENIED, sut.uiState.value.permission)
    }

    @Test
    fun `coming back from system settings picks up the new status`() {
        val sut = makeSut()
        sut.load()
        permission.current = NotificationPermissionStatus.GRANTED

        sut.refreshPermission()

        assertEquals(NotificationPermissionStatus.GRANTED, sut.uiState.value.permission)
    }
}
