package uk.towncrierapp.app

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import uk.towncrierapp.domain.reviewprompt.ReviewSignal
import uk.towncrierapp.presentation.sharing.DeepLinkResolution
import uk.towncrierapp.presentation.sharing.DeepLinkViewModel

/** Resolves the ready App Link and navigates to it. A link that fails to resolve is dropped. */
@Composable
internal fun DeepLinkDispatcher(shell: Shell) {
    val appGraph = shell.appGraph
    val deepLinkViewModel: DeepLinkViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer {
                        DeepLinkViewModel(
                            appGraph.applications.repository,
                            onOpenedAlert = { appGraph.reviewPrompt.tracker.recordSignal(ReviewSignal.OpenedAlert) },
                        )
                    }
                },
        )
    val readyLink by appGraph.pendingLinkHolder.readyLink.collectAsStateWithLifecycle()
    val deepLinkState by deepLinkViewModel.uiState.collectAsStateWithLifecycle()

    LaunchedEffect(readyLink) {
        readyLink?.let {
            deepLinkViewModel.resolve(it)
            appGraph.pendingLinkHolder.consume()
        }
    }

    LaunchedEffect(deepLinkState.resolution) {
        val resolution = deepLinkState.resolution ?: return@LaunchedEffect
        when (resolution) {
            is DeepLinkResolution.ShowApplication -> {
                shell.navController.navigateToTab(Applications)
                shell.navController.openApplication(shell.entities, resolution.application)
            }

            DeepLinkResolution.ShowApplicationsList -> {
                shell.navController.navigateToTab(Applications)
            }
        }
        deepLinkViewModel.consumeResolution()
    }
}
