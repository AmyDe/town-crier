package uk.towncrierapp.presentation.features.pushnudge

import kotlinx.coroutines.flow.MutableStateFlow
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.extension.ExtendWith
import uk.towncrierapp.domain.notifications.FakeNotificationPermission
import uk.towncrierapp.domain.notifications.NotificationPermissionStatus
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.MainDispatcherExtension
import kotlin.test.assertEquals
import kotlin.test.assertNull

@ExtendWith(MainDispatcherExtension::class)
class PushNudgeViewModelTest {
    private val permission = FakeNotificationPermission(NotificationPermissionStatus.NOT_DETERMINED)
    private val tier = MutableStateFlow(SubscriptionTier.PERSONAL)

    private fun makeSut(isPushAvailable: Boolean = true) = PushNudgeViewModel(permission, tier, isPushAvailable)

    @Test
    fun `hidden until the status is read`() {
        assertNull(makeSut().uiState.value.status)
    }

    @Test
    fun `a paid account that has not been asked is nudged to turn notifications on`() {
        val sut = makeSut()

        sut.refresh()

        assertEquals(NotificationPermissionStatus.NOT_DETERMINED, sut.uiState.value.status)
    }

    @Test
    fun `a paid account with notifications off is nudged towards settings`() {
        permission.current = NotificationPermissionStatus.DENIED
        val sut = makeSut()

        sut.refresh()

        assertEquals(NotificationPermissionStatus.DENIED, sut.uiState.value.status)
    }

    @Test
    fun `hidden when notifications are on`() {
        permission.current = NotificationPermissionStatus.GRANTED
        val sut = makeSut()

        sut.refresh()

        assertNull(sut.uiState.value.status)
    }

    @Test
    fun `hidden on the free tier`() {
        tier.value = SubscriptionTier.FREE
        val sut = makeSut()

        sut.refresh()

        assertNull(sut.uiState.value.status)
    }

    @Test
    fun `a tier change shows the nudge without another visit`() {
        tier.value = SubscriptionTier.FREE
        val sut = makeSut()
        sut.refresh()

        tier.value = SubscriptionTier.PRO

        assertEquals(NotificationPermissionStatus.NOT_DETERMINED, sut.uiState.value.status)
    }

    @Test
    fun `the answer to the system dialog is recorded and read back`() {
        val sut = makeSut()
        sut.refresh()
        permission.current = NotificationPermissionStatus.GRANTED

        sut.onPermissionRequested()

        assertEquals(1, permission.recordRequestCalls.size)
        assertNull(sut.uiState.value.status)
    }

    @Test
    fun `a return from settings reads the status again`() {
        permission.current = NotificationPermissionStatus.DENIED
        val sut = makeSut()
        sut.refresh()
        permission.current = NotificationPermissionStatus.GRANTED

        sut.refresh()

        assertNull(sut.uiState.value.status)
    }

    @Test
    fun `hidden in a build that cannot receive push`() {
        val sut = makeSut(isPushAvailable = false)

        sut.refresh()

        assertNull(sut.uiState.value.status)
    }
}
