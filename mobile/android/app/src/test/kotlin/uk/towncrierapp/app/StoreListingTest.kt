package uk.towncrierapp.app

import org.junit.jupiter.api.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse

class StoreListingTest {
    private val opened = mutableListOf<String>()

    @Test
    fun `rating the app opens the listing in Play`() {
        openStoreListing {
            opened += it
            true
        }

        assertEquals(listOf("market://details?id=uk.towncrierapp.mobile"), opened)
    }

    @Test
    fun `without the Play app the listing opens on the web`() {
        openStoreListing {
            opened += it
            it.startsWith("https:")
        }

        assertEquals("https://play.google.com/store/apps/details?id=uk.towncrierapp.mobile", opened.last())
    }

    @Test
    fun `a listing that nothing can show is reported as not opened`() {
        assertFalse(openStoreListing { false })
    }
}
