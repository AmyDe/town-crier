package uk.towncrierapp.data.legal

import kotlinx.coroutines.test.runTest
import org.junit.jupiter.params.ParameterizedTest
import org.junit.jupiter.params.provider.EnumSource
import uk.towncrierapp.domain.legal.LegalDocumentType
import java.io.File
import kotlin.test.assertEquals
import kotlin.test.assertTrue

/** Loads the files that ship in the app. A document that does not decode crashes the legal screen. */
class BundledLegalDocumentsTest {
    private val assets =
        File(requireNotNull(System.getProperty("assets.dir")) { "assets.dir is not set: run the tests through Gradle" })

    @ParameterizedTest
    @EnumSource(LegalDocumentType::class)
    fun `each bundled legal document loads with its own title and text in every section`(type: LegalDocumentType) =
        runTest {
            val document = LegalDocumentLoader({ path -> File(assets, path).readText() }).document(type)

            val title =
                when (type) {
                    LegalDocumentType.PRIVACY_POLICY -> "Privacy Policy"
                    LegalDocumentType.TERMS_OF_SERVICE -> "Terms of Service"
                }
            assertEquals(title, document.title)
            assertTrue(document.sections.isNotEmpty())
            assertTrue(document.sections.all { it.heading.isNotBlank() && it.body.isNotBlank() })
        }
}
