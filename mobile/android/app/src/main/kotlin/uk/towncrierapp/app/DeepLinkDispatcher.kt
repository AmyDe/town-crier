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
import uk.towncrierapp.presentation.sharing.LinkErrorDialog

/** Resolves the ready link and navigates to it, or says why it could not. */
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
                            markRead = { appGraph.applications.notificationStateRepository.markRead(listOf(it)) },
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
                shell.navController.openApplication(shell.entities, resolution.application, resolution.isCurrent)
            }

            DeepLinkResolution.ShowApplicationsList -> {
                shell.navController.navigateToTab(Applications)
            }
        }
        deepLinkViewModel.consumeResolution()
    }

    deepLinkState.error?.let { error ->
        LinkErrorDialog(error = error, onDismiss = deepLinkViewModel::consumeError)
    }
}
