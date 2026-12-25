package uk.towncrierapp.app

import org.junit.jupiter.api.Test
import org.w3c.dom.Element
import uk.towncrierapp.mobile.BuildConfig
import java.io.File
import javax.xml.parsers.DocumentBuilderFactory
import kotlin.test.assertEquals

private const val REDIRECT_ACTIVITY = "com.auth0.android.provider.RedirectActivity"

/** The URLs that the Auth0 application must list, as this variant's merged manifest receives them. */
class AuthCallbackSchemeTest {
    private val callbackUrls =
        mapOf(
            "uk.towncrierapp.mobile" to
                "uk.towncrierapp.mobile://towncrierapp.uk.auth0.com/android/uk.towncrierapp.mobile/callback",
            "uk.towncrierapp.mobile.dev" to
                "uk.towncrierapp.mobile.dev://towncrierapp.uk.auth0.com/android/uk.towncrierapp.mobile.dev/callback",
        )

    private fun redirectData(): Element {
        val path = checkNotNull(System.getProperty("merged.manifest")) { "the build must pass merged.manifest" }
        val activities =
            DocumentBuilderFactory
                .newInstance()
                .newDocumentBuilder()
                .parse(File(path))
                .getElementsByTagName("activity")
        val redirect =
            (0 until activities.length)
                .map { activities.item(it) as Element }
                .single { it.getAttribute("android:name") == REDIRECT_ACTIVITY }
        return redirect.getElementsByTagName("data").item(0) as Element
    }

    @Test
    fun `the manifest receives the callback URL of this applicationId`() {
        val data = redirectData()
        val url =
            data.getAttribute("android:scheme") + "://" + data.getAttribute("android:host") +
                data.getAttribute("android:pathPrefix")

        assertEquals(callbackUrls.getValue(BuildConfig.APPLICATION_ID), url)
    }

    @Test
    fun `the scheme the code passes to the SDK is the one in the manifest`() {
        assertEquals(redirectData().getAttribute("android:scheme"), AUTH0_SCHEME)
    }
}
