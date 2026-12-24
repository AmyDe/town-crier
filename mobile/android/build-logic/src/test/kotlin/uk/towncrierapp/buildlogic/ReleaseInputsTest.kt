package uk.towncrierapp.buildlogic

import kotlin.test.Test
import kotlin.test.assertContains
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertIs
import kotlin.test.assertTrue

class ReleaseInputsTest {
    private val allSigningInputs =
        mapOf(
            "ANDROID_UPLOAD_KEYSTORE_PATH" to "/tmp/upload.jks",
            "ANDROID_KEYSTORE_PASSWORD" to "store-secret",
            "ANDROID_KEY_ALIAS" to "upload",
            "ANDROID_KEY_PASSWORD" to "key-secret",
        )

    @Test
    fun `with no signing input the release is unsigned`() {
        assertEquals(ReleaseSigning.Unsigned, releaseSigning { null })
    }

    @Test
    fun `empty signing inputs count as unset`() {
        assertEquals(ReleaseSigning.Unsigned, releaseSigning { "" })
    }

    @Test
    fun `with all four signing inputs the release is signed with them`() {
        val signing = assertIs<ReleaseSigning.Signed>(releaseSigning(allSigningInputs::get))

        assertEquals("/tmp/upload.jks", signing.storeFile)
        assertEquals("store-secret", signing.storePassword)
        assertEquals("upload", signing.keyAlias)
        assertEquals("key-secret", signing.keyPassword)
    }

    @Test
    fun `some signing inputs name exactly the missing ones`() {
        val some = allSigningInputs - "ANDROID_KEY_ALIAS" - "ANDROID_KEY_PASSWORD"

        assertEquals(
            ReleaseSigning.Incomplete(listOf("ANDROID_KEY_ALIAS", "ANDROID_KEY_PASSWORD")),
            releaseSigning(some::get),
        )
    }

    @Test
    fun `incomplete signing is a problem that names inputs and prints no value`() {
        val some = allSigningInputs - "ANDROID_KEY_PASSWORD"

        val problem = releaseProblems(releaseSigning(some::get), "a-real-key").single()

        assertContains(problem, "ANDROID_KEY_PASSWORD")
        assertFalse("store-secret" in problem)
    }

    @Test
    fun `a blank Maps key is a problem that says what to set`() {
        val problem = releaseProblems(ReleaseSigning.Unsigned, "  ").single()

        assertContains(problem, "MAPS_API_KEY")
        assertContains(problem, "-PMAPS_API_KEY=")
    }

    @Test
    fun `an unsigned release accepts the placeholder Maps key`() {
        assertTrue(releaseProblems(ReleaseSigning.Unsigned, PLACEHOLDER_MAPS_API_KEY).isEmpty())
    }

    @Test
    fun `a signed release rejects the placeholder Maps key`() {
        val problem = releaseProblems(releaseSigning(allSigningInputs::get), PLACEHOLDER_MAPS_API_KEY).single()

        assertContains(problem, PLACEHOLDER_MAPS_API_KEY)
    }

    @Test
    fun `a signed release accepts a real Maps key`() {
        assertTrue(releaseProblems(releaseSigning(allSigningInputs::get), "a-real-key").isEmpty())
    }

    @Test
    fun `the version code is 1 when none is passed`() {
        assertEquals(1, versionCodeFrom(null))
    }

    @Test
    fun `a passed version code is used`() {
        assertEquals(42, versionCodeFrom("42"))
    }

    @Test
    fun `a version code that is not a positive integer is rejected`() {
        listOf("0", "-3", "1.5", "abc", "", "99999999999").forEach { value ->
            val failure = assertFailsWith<IllegalArgumentException> { versionCodeFrom(value) }

            assertContains(failure.message.orEmpty(), "versionCode")
        }
    }
}
