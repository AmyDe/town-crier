// The route is named for its screen, not for the file.
@file:Suppress("MatchingDeclarationName")

package uk.towncrierapp.app

import androidx.compose.runtime.Composable
import androidx.lifecycle.viewmodel.compose.viewModel
import androidx.lifecycle.viewmodel.initializer
import androidx.lifecycle.viewmodel.viewModelFactory
import androidx.navigation.NavGraphBuilder
import androidx.navigation.compose.composable
import kotlinx.serialization.Serializable
import uk.towncrierapp.presentation.features.OnScreenAppear
import uk.towncrierapp.presentation.features.webhooks.WebhookRoute
import uk.towncrierapp.presentation.features.webhooks.WebhookViewModel

/** The alert webhook, opened from a Settings row. */
@Serializable
internal data object WebhooksDestination

internal fun NavGraphBuilder.webhooksNavGraph(shell: Shell) {
    composable<WebhooksDestination> { WebhooksContent(shell) }
}

@Composable
private fun WebhooksContent(shell: Shell) {
    val webhooks = shell.appGraph.webhooks
    val viewModel: WebhookViewModel =
        viewModel(
            factory =
                viewModelFactory {
                    initializer { WebhookViewModel(webhooks.repository, webhooks.secretClipboard, shell.tier) }
                },
        )
    OnScreenAppear(viewModel::load)
    WebhookRoute(
        viewModel = viewModel,
        onBack = shell.navController::popBackStack,
        onViewPlans = shell.session::openPaywall,
    )
}
