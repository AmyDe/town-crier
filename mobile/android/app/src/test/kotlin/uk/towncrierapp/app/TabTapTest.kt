package uk.towncrierapp.app

import org.junit.jupiter.api.Test
import uk.towncrierapp.presentation.features.LeaveGuard
import kotlin.test.assertEquals

class TabTapTest {
    private val tabs = listOf("applications", "zones", "saved", "map")
    private val guard = LeaveGuard()
    private var timesAsked = 0

    private fun tap(
        tapped: String,
        backStack: List<String>,
    ) = tabTap(tapped, currentTabOf(backStack), backStack.last(), guard)

    private fun currentTabOf(backStack: List<String>) = currentTab(tabs, backStack.last()) { it in backStack }

    @Test
    fun `the current tab is the one whose root is under the screen on show`() {
        assertEquals("applications", currentTabOf(listOf("applications")))
        assertEquals("applications", currentTabOf(listOf("applications", "settings")))
        assertEquals("map", currentTabOf(listOf("applications", "map", "detail")))
    }

    @Test
    fun `with no destination yet the first tab is current and the back stack is not asked`() {
        val selected =
            currentTab(tabs, currentRoute = null) { error("You must call setGraph() before calling getGraph()") }

        assertEquals("applications", selected)
    }

    @Test
    fun `a detail restored with its tab belongs to that tab, so its tap returns to it`() {
        val restored = listOf("applications", "map", "detail")

        assertEquals(TabTap.RETURN_TO_ROOT, tap("map", restored))
        assertEquals(TabTap.SWITCH, tap("applications", restored))
    }

    @Test
    fun `tapping the current tab from a screen above it goes back to the tab`() {
        assertEquals(TabTap.RETURN_TO_ROOT, tap("applications", listOf("applications", "settings")))
    }

    @Test
    fun `tapping the tab already showing is an ordinary switch`() {
        assertEquals(TabTap.SWITCH, tap("saved", listOf("applications", "saved")))
    }

    @Test
    fun `a screen with something to lose is asked before a tab tap removes it`() {
        guard.hold { timesAsked++ }

        assertEquals(TabTap.ASKING, tap("zones", listOf("applications", "zones", "editor")))
        assertEquals(1, timesAsked)
    }

    @Test
    fun `switching to another tab keeps the screen, so nothing is asked`() {
        guard.hold { timesAsked++ }

        assertEquals(TabTap.SWITCH, tap("map", listOf("applications", "zones", "editor")))
        assertEquals(0, timesAsked)
    }
}
