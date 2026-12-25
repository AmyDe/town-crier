package uk.towncrierapp.data.notifications

import androidx.datastore.preferences.core.PreferenceDataStoreFactory
import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import org.junit.jupiter.api.io.TempDir
import uk.towncrierapp.domain.notifications.NotificationPermissionStatus
import java.io.File
import kotlin.test.assertEquals

class DataStoreNotificationPermissionTest {
    @TempDir
    lateinit var directory: File

    private var enabled = false
    private var channelBlocked = false

    private fun kotlinx.coroutines.test.TestScope.makeSut(canPrompt: Boolean = true) =
        DataStoreNotificationPermission(
            PreferenceDataStoreFactory.create(scope = backgroundScope) { File(directory, "p.preferences_pb") },
            isEnabled = { enabled },
            canPrompt = canPrompt,
            isChannelBlocked = { channelBlocked },
        )

    @Test
    fun `notifications that are on read as granted`() =
        runTest {
            enabled = true

            assertEquals(NotificationPermissionStatus.GRANTED, makeSut().status())
        }

    @Test
    fun `off and never asked reads as not determined until a request is recorded`() =
        runTest {
            val sut = makeSut()
            assertEquals(NotificationPermissionStatus.NOT_DETERMINED, sut.status())

            sut.recordRequest()

            assertEquals(NotificationPermissionStatus.DENIED, sut.status())
        }

    @Test
    fun `off where Android cannot prompt reads as denied`() =
        runTest {
            assertEquals(NotificationPermissionStatus.DENIED, makeSut(canPrompt = false).status())
        }

    @Test
    fun `a blocked alerts channel reads as denied even while notifications are on`() =
        runTest {
            enabled = true
            channelBlocked = true

            assertEquals(NotificationPermissionStatus.DENIED, makeSut().status())
        }
}
