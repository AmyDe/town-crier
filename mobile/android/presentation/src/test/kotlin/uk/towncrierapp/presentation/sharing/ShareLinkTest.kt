package uk.towncrierapp.presentation.sharing

import uk.towncrierapp.domain.applications.ShareDestination
import kotlin.test.Test
import kotlin.test.assertEquals
import kotlin.test.assertTrue

class ShareLinkTest {
    @Test
    fun `a link code is six ASCII letters or digits`() {
        val codes = List(200) { ShareLinkCode.generate() }

        assertTrue(codes.all { Regex("[A-Za-z0-9]{6}").matches(it) }, codes.toString())
        assertTrue(codes.distinct().size > 190)
    }

    @Test
    fun `the chosen app maps to its destination`() {
        val expected =
            mapOf(
                "com.google.android.apps.messaging" to ShareDestination.MESSAGES,
                "com.samsung.android.messaging" to ShareDestination.MESSAGES,
                "com.google.android.gm" to ShareDestination.MAIL,
                "com.microsoft.office.outlook" to ShareDestination.MAIL,
                "com.whatsapp" to ShareDestination.WHATSAPP,
                "com.whatsapp.w4b" to ShareDestination.WHATSAPP,
                "com.facebook.katana" to ShareDestination.FACEBOOK,
                "org.example.notes" to ShareDestination.OTHER,
            )

        expected.forEach { (app, destination) -> assertEquals(destination, shareDestinationFor(app), app) }
        assertEquals(ShareDestination.OTHER, shareDestinationFor(null))
    }
}
