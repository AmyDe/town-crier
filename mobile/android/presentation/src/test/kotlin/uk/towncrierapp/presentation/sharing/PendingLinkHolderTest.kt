package uk.towncrierapp.presentation.sharing

import uk.towncrierapp.domain.applications.PlanningApplicationId
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertNull

class PendingLinkHolderTest {
    private val link = DeepLink.ShareApplication(authoritySlug = "camden", ref = "24/0001")

    @Test
    fun `a link received while signed out is held, not surfaced`() {
        val holder = PendingLinkHolder()

        holder.linkReceived(link)

        assertNull(holder.readyLink.value)
    }

    @Test
    fun `a held link is surfaced the moment authentication completes`() {
        val holder = PendingLinkHolder()
        holder.linkReceived(link)

        holder.onAuthenticationChanged(authenticated = true)

        assertEquals(link, holder.readyLink.value)
    }

    @Test
    fun `a link received while already signed in is surfaced immediately`() {
        val holder = PendingLinkHolder()
        holder.onAuthenticationChanged(authenticated = true)

        holder.linkReceived(link)

        assertEquals(link, holder.readyLink.value)
    }

    @Test
    fun `consume clears the ready link so it is only dispatched once`() {
        val holder = PendingLinkHolder()
        holder.onAuthenticationChanged(authenticated = true)
        holder.linkReceived(link)

        holder.consume()

        assertNull(holder.readyLink.value)
    }

    @Test
    fun `signing out after holding a link does not surface it retroactively`() {
        val holder = PendingLinkHolder()
        holder.linkReceived(link)

        holder.onAuthenticationChanged(authenticated = false)

        assertNull(holder.readyLink.value)
    }

    @Test
    fun `a second link received while authenticated replaces the first`() {
        val holder = PendingLinkHolder()
        holder.onAuthenticationChanged(authenticated = true)
        val second = DeepLink.ShareApplication(authoritySlug = "croydon", ref = "23/03456/FUL")

        holder.linkReceived(link)
        holder.linkReceived(second)

        assertEquals(second, holder.readyLink.value)
    }

    @Test
    fun `a link surfaced to one account is dropped when it signs out`() {
        val holder = PendingLinkHolder()
        holder.onAuthenticationChanged(authenticated = true)
        holder.linkReceived(link)

        holder.onAuthenticationChanged(authenticated = false)
        holder.onAuthenticationChanged(authenticated = true)

        assertNull(holder.readyLink.value)
    }

    @Test
    fun `a link received after sign-out is held for the next sign-in`() {
        val holder = PendingLinkHolder()
        holder.onAuthenticationChanged(authenticated = true)
        holder.onAuthenticationChanged(authenticated = false)

        holder.linkReceived(link)
        holder.onAuthenticationChanged(authenticated = false)
        holder.onAuthenticationChanged(authenticated = true)

        assertEquals(link, holder.readyLink.value)
    }

    @Test
    fun `a share link is offered to a signed-out user`() {
        val holder = PendingLinkHolder()

        holder.linkReceived(link)

        assertEquals(link, holder.signedOutLink.value)
    }

    @Test
    fun `a share link opened while signed out does not open again after sign-in`() {
        val holder = PendingLinkHolder()
        holder.linkReceived(link)

        holder.consumeSignedOut()
        holder.onAuthenticationChanged(authenticated = true)

        assertNull(holder.signedOutLink.value)
        assertNull(holder.readyLink.value)
    }

    @Test
    fun `a share link not yet opened when sign-in completes goes to the account`() {
        val holder = PendingLinkHolder()
        holder.linkReceived(link)

        holder.onAuthenticationChanged(authenticated = true)

        assertNull(holder.signedOutLink.value)
        assertEquals(link, holder.readyLink.value)
    }

    @Test
    fun `a link that needs an account is never offered signed out`() {
        val holder = PendingLinkHolder()

        holder.linkReceived(DeepLink.ApplicationDetail(PlanningApplicationId("301", "24/1")))
        holder.linkReceived(DeepLink.ApplicationsList)

        assertNull(holder.signedOutLink.value)
    }

    @Test
    fun `a signed-in user's share link is not offered as signed out`() {
        val holder = PendingLinkHolder()
        holder.onAuthenticationChanged(authenticated = true)

        holder.linkReceived(link)

        assertNull(holder.signedOutLink.value)
    }
}
