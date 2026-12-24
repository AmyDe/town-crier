// The route is named for its screen, not for the file.
@file:Suppress("MatchingDeclarationName")

package uk.towncrierapp.app

import androidx.compose.runtime.Composable
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.NavBackStackEntry
import androidx.navigation.NavGraphBuilder
import androidx.navigation.NavHostController
import androidx.navigation.compose.composable
import androidx.navigation.toRoute
import kotlinx.serialization.Serializable
import uk.towncrierapp.domain.legal.LegalDocumentType
import uk.towncrierapp.presentation.features.legal.LegalDocumentRoute
import uk.towncrierapp.presentation.features.legal.LegalDocumentViewModel

/** A bundled legal document. [documentType] is a [LegalDocumentType] name. */
@Serializable
internal data class LegalDocumentDestination(
    val documentType: String,
)

internal fun NavHostController.openLegalDocument(type: LegalDocumentType) {
    navigate(LegalDocumentDestination(documentType = type.name))
}

internal fun NavGraphBuilder.legalNavGraph(shell: Shell) {
    composable<LegalDocumentDestination> { entry -> LegalDocumentContent(entry, shell) }
}

@Composable
private fun LegalDocumentContent(
    entry: NavBackStackEntry,
    shell: Shell,
) {
    val type = LegalDocumentType.valueOf(entry.toRoute<LegalDocumentDestination>().documentType)
    val viewModel: LegalDocumentViewModel =
        viewModel(
            factory =
                viewModelFactory { initializer { LegalDocumentViewModel(shell.appGraph.legal.repository, type) } },
        )
    LegalDocumentRoute(viewModel = viewModel, onBack = shell.navController::popBackStack)
}
