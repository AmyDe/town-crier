package uk.towncrierapp.presentation.sharing

import org.junit.jupiter.api.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class IncomingLinkTest {
    private val url = "https://share.towncrierapp.uk/a/camden/24/0001"
    private val link = DeepLink.ShareApplication(authoritySlug = "camden", ref = "24/0001")

    @Test
    fun `a fresh intent opens its link`() {
        assertEquals(link, linkToOpen(url, isRecreation = false, isFromRecents = false))
    }

    @Test
    fun `recreating the activity does not open the link again`() {
        assertNull(linkToOpen(url, isRecreation = true, isFromRecents = false))
    }

    @Test
    fun `relaunching from Recents does not open the link again`() {
        assertNull(linkToOpen(url, isRecreation = false, isFromRecents = true))
    }

    @Test
    fun `a launcher intent carries no link`() {
        assertNull(linkToOpen(null, isRecreation = false, isFromRecents = false))
    }

    @Test
    fun `the same link tapped twice opens twice`() {
        val holder = PendingLinkHolder()
        holder.onAuthenticationChanged(authenticated = true)
        val opened = mutableListOf<DeepLink>()

        repeat(2) {
            linkToOpen(url, isRecreation = false, isFromRecents = false)?.let(holder::linkReceived)
            holder.readyLink.value?.let(opened::add)
            holder.consume()
        }

        assertEquals(listOf<DeepLink>(link, link), opened)
    }
}
