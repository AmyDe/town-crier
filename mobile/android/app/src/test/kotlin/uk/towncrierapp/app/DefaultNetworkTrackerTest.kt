package uk.towncrierapp.app

import org.junit.jupiter.api.Test
import uk.towncrierapp.data.api.DefaultNetworkListener
import kotlin.test.assertEquals

class DefaultNetworkTrackerTest {
    private val events = mutableListOf<String>()
    private val tracker =
        DefaultNetworkTracker<String>(
            object : DefaultNetworkListener {
                override fun onDefaultNetworkChanged() {
                    events += "changed"
                }

                override fun onDefaultNetworkLost() {
                    events += "lost"
                }
            },
        )

    @Test
    fun `losing the default network is reported as lost`() {
        tracker.available("wifi")

        tracker.lost("wifi")

        assertEquals(listOf("changed", "lost"), events)
    }

    @Test
    fun `losing a network that another one already replaced is not reported`() {
        tracker.available("wifi")
        tracker.available("mobile")

        tracker.lost("wifi")

        assertEquals(listOf("changed", "changed"), events)
    }

    @Test
    fun `a network that comes back is reported as a change`() {
        tracker.available("wifi")
        tracker.lost("wifi")

        tracker.available("wifi")

        assertEquals(listOf("changed", "lost", "changed"), events)
    }
}
