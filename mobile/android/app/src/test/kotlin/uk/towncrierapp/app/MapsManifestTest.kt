package uk.towncrierapp.app

import org.junit.jupiter.api.Test
import kotlin.test.assertEquals

class MapsManifestTest {
    @Test
    fun `the legacy map renderer finds the Apache HTTP classes it needs`() {
        val library =
            mergedManifestElements("uses-library")
                .single { it.getAttribute("android:name") == "org.apache.http.legacy" }

        assertEquals("false", library.getAttribute("android:required"))
    }
}
