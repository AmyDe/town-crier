package uk.towncrierapp.app

import uk.towncrierapp.data.legal.LegalDocumentLoader
import uk.towncrierapp.domain.legal.LegalDocumentRepository

internal class LegalGraph(
    core: AppCore,
) {
    val repository: LegalDocumentRepository =
        LegalDocumentLoader({ assetPath ->
            core.platform.context.value.assets
                .open(assetPath)
                .bufferedReader()
                .use { it.readText() }
        })
}
