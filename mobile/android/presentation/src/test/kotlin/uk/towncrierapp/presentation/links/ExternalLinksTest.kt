package uk.towncrierapp.presentation.links

import org.junit.jupiter.api.Test
import kotlin.test.assertEquals
import kotlin.test.assertFalse
import kotlin.test.assertTrue

class ExternalLinksTest {
    private val launched = mutableListOf<String>()

    private fun open(url: String) =
        openIfAllowed(url) {
            launched += it
            true
        }

    @Test
    fun `web and Play addresses are opened`() {
        val urls =
            listOf(
                "https://planning.example.org/app?ref=24/0001 A|B",
                "http://planning.example.org",
                "HTTPS://planning.example.org",
                "market://details?id=uk.towncrierapp.mobile",
            )

        urls.forEach { assertTrue(open(it), it) }

        assertEquals(urls, launched)
    }

    @Test
    fun `no other kind of address is opened`() {
        val urls =
            listOf(
                "intent://scan/#Intent;scheme=zxing;end",
                "file:///data/data/uk.towncrierapp.mobile",
                "content://uk.towncrierapp.mobile.fileprovider/x",
                "javascript:alert(1)",
                "tel:999",
                "planning.example.org",
                " https://planning.example.org",
                "",
            )

        urls.forEach { assertFalse(open(it), it) }

        assertEquals(emptyList(), launched)
    }

    @Test
    fun `an address nothing can show is reported as not opened`() {
        assertFalse(openIfAllowed("https://planning.example.org") { false })
    }
}
