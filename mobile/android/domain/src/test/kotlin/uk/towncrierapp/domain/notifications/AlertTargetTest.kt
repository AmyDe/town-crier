package uk.towncrierapp.domain.notifications

import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.applications.PlanningApplicationId
import kotlin.test.assertEquals
import kotlin.test.assertNull

class AlertTargetTest {
    private val single = mapOf("kind" to "alert", "applicationRef" to "24/00123/FUL", "authorityId" to "9001")

    @Test
    fun `both keys name the application to open`() {
        assertEquals(PlanningApplicationId("9001", "24/00123/FUL"), alertTarget(single))
    }

    @Test
    fun `one key alone opens nothing`() {
        assertNull(alertTarget(single - "applicationRef"))
        assertNull(alertTarget(single - "authorityId"))
    }

    @Test
    fun `summaries and the digest open nothing`() {
        assertNull(alertTarget(mapOf("kind" to "zoneSummary", "watchZoneId" to "zone-1")))
        assertNull(alertTarget(mapOf("kind" to "savedSummary")))
        assertNull(alertTarget(mapOf("kind" to "digest")))
        assertNull(alertTarget(emptyMap()))
    }

    @Test
    fun `an authority that is not a positive number opens nothing`() {
        listOf("", "abc", "-1", "0", "9001/../me", " 9001", "99999999999999999999").forEach {
            assertNull(alertTarget(single + ("authorityId" to it)), it)
        }
    }

    @Test
    fun `a reference that could change the request path opens nothing`() {
        listOf("", "  ", "../../me", "24/./FUL", "a?b", "a#b", "a\nb", "a\\b", "x".repeat(201)).forEach {
            assertNull(alertTarget(single + ("applicationRef" to it)), it)
        }
    }
}
