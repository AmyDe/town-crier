package uk.towncrierapp.app

import org.junit.jupiter.api.Test
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class TabTapTest {
    @Test
    fun `tapping the current tab from a screen above it goes back to the tab`() {
        assertTrue(returnsToTabRoot(tapped = "applications", currentTab = "applications", currentRoute = "settings"))
    }

    @Test
    fun `tapping another tab, or the tab already showing, is an ordinary switch`() {
        assertFalse(returnsToTabRoot(tapped = "saved", currentTab = "applications", currentRoute = "settings"))
        assertFalse(returnsToTabRoot(tapped = "saved", currentTab = "saved", currentRoute = "saved"))
    }
}
