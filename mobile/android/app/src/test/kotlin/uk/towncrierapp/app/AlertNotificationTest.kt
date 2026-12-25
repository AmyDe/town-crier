package uk.towncrierapp.app

import org.junit.jupiter.api.Test
import kotlin.test.assertEquals
import kotlin.test.assertNotEquals
import kotlin.test.assertNull

class AlertNotificationTest {
    private val data = mapOf("kind" to "alert", "applicationRef" to "24/00123/FUL", "authorityId" to "9001")

    @Test
    fun `a push with a tag replaces the earlier one with that tag`() {
        val alert = alertNotification("Title", "Body", "tag-1", "message-1", data)

        assertEquals(AlertNotification("Title", "Body", "tag-1", 0, data), alert)
    }

    @Test
    fun `untagged pushes stack`() {
        val first = alertNotification("Town Crier", "3 new applications this week", null, "message-1", data)
        val second = alertNotification("Town Crier", "3 new applications this week", null, "message-2", data)

        assertNotEquals(first?.id, second?.id)
    }

    @Test
    fun `a push without a title and a body shows nothing`() {
        assertNull(alertNotification(null, "Body", "tag", "message-1", data))
        assertNull(alertNotification("Title", null, "tag", "message-1", data))
        assertNull(alertNotification("", "Body", "tag", "message-1", data))
    }
}
