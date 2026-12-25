package uk.towncrierapp.app

import org.junit.jupiter.api.Test
import org.w3c.dom.Element
import java.io.File
import javax.xml.parsers.DocumentBuilderFactory
import kotlin.test.assertEquals
import kotlin.test.assertFalse

/** What Firebase may do on its own, as this variant's merged manifest tells it. */
class PushManifestTest {
    private fun elements(tag: String): List<Element> {
        val path = checkNotNull(System.getProperty("merged.manifest")) { "the build must pass merged.manifest" }
        val nodes =
            DocumentBuilderFactory
                .newInstance()
                .newDocumentBuilder()
                .parse(File(path))
                .getElementsByTagName(tag)
        return (0 until nodes.length).map { nodes.item(it) as Element }
    }

    private fun metaData(name: String): String =
        elements("meta-data").single { it.getAttribute("android:name") == name }.getAttribute("android:value")

    @Test
    fun `no token is made until the app asks for one`() {
        assertEquals("false", metaData("firebase_messaging_auto_init_enabled"))
    }

    @Test
    fun `analytics and delivery metrics are off`() {
        assertEquals("true", metaData("firebase_analytics_collection_deactivated"))
        assertEquals("false", metaData("delivery_metrics_exported_to_big_query_enabled"))
    }

    @Test
    fun `Firebase does not start itself`() {
        assertFalse(
            elements("provider").any { it.getAttribute("android:name").endsWith("FirebaseInitProvider") },
        )
    }

    @Test
    fun `the default channel is the one the server names`() {
        assertEquals(ALERTS_CHANNEL_ID, metaData("com.google.firebase.messaging.default_notification_channel_id"))
    }
}
