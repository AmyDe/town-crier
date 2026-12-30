package uk.towncrierapp.presentation.subscriptions

import kotlin.test.Test
import kotlin.test.assertEquals

class ManageSubscriptionTest {
    @Test
    fun `a known product opens its own page`() {
        assertEquals(
            "https://play.google.com/store/account/subscriptions?sku=uk.towncrierapp.pro&package=uk.towncrierapp.mobile.dev",
            manageSubscriptionUrl("uk.towncrierapp.pro", "uk.towncrierapp.mobile.dev"),
        )
    }

    @Test
    fun `an unknown product opens the list`() {
        assertEquals("https://play.google.com/store/account/subscriptions", manageSubscriptionUrl(null, "any"))
    }
}
