package uk.towncrierapp.presentation.features.webhooks

import android.content.res.Configuration
import androidx.activity.compose.LocalActivity
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.key
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalFocusManager
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.domain.webhooks.SigningSecret
import uk.towncrierapp.domain.webhooks.Webhook
import uk.towncrierapp.domain.webhooks.WebhookFormat
import uk.towncrierapp.domain.webhooks.WebhookStatus
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.FormColumn
import uk.towncrierapp.presentation.links.rememberWebPageOpener
import java.time.Instant

@Composable
public fun WebhookRoute(
    viewModel: WebhookViewModel,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
    onViewPlans: (() -> Unit)? = null,
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val activity = LocalActivity.current
    val focusManager = LocalFocusManager.current
    val snackbarHost = remember { SnackbarHostState() }
    val openPage = rememberWebPageOpener(snackbarHost)

    // A rotation rebuilds the screen, and must not lose a secret that is shown only once.
    DisposableEffect(viewModel) {
        onDispose { if (activity?.isChangingConfigurations != true) viewModel.reset() }
    }

    fun act(action: () -> Unit): () -> Unit =
        {
            focusManager.clearFocus()
            action()
        }

    WebhookScreen(
        state = state,
        onBack = onBack,
        onRetry = viewModel::load,
        formActions =
            WebhookFormActions(
                onUrlChange = viewModel::setUrl,
                onFormatChange = viewModel::setFormat,
                onSave = act(viewModel::save),
                onRevealSecret = viewModel.secretControls::reveal,
                onCopySecret = viewModel.secretControls::copy,
                onOpenPage = { openPage(it) },
            ),
        onSendTest = act(viewModel::sendTest),
        onRotateSecret = act(viewModel::rotateSecret),
        onRemove = act { viewModel.askToRemove(true) },
        modifier = modifier,
        snackbarHost = snackbarHost,
        onViewPlans = onViewPlans,
    )

    if (state.isConfirmingRemove) {
        RemoveWebhookDialog(onConfirm = viewModel::confirmRemove, onDismiss = { viewModel.askToRemove(false) })
    }
}

/** What the editable form and its secret block can do. */
internal class WebhookFormActions(
    val onUrlChange: (String) -> Unit = {},
    val onFormatChange: (WebhookFormat) -> Unit = {},
    val onSave: () -> Unit = {},
    val onRevealSecret: () -> Unit = {},
    val onCopySecret: () -> Unit = {},
    val onOpenPage: (String) -> Unit = {},
)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun WebhookScreen(
    state: WebhookUiState,
    onBack: () -> Unit,
    onRetry: () -> Unit,
    formActions: WebhookFormActions,
    onSendTest: () -> Unit,
    onRotateSecret: () -> Unit,
    onRemove: () -> Unit,
    modifier: Modifier = Modifier,
    snackbarHost: SnackbarHostState = remember { SnackbarHostState() },
    onViewPlans: (() -> Unit)? = null,
) {
    Scaffold(
        modifier = modifier,
        snackbarHost = { SnackbarHost(snackbarHost) },
        topBar = {
            TopAppBar(
                title = { Text(stringResource(R.string.webhooks_title)) },
                navigationIcon = {
                    IconButton(onClick = onBack) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                            contentDescription = stringResource(R.string.back_content_description),
                        )
                    }
                },
            )
        },
    ) { contentPadding ->
        FormColumn(
            modifier = Modifier.padding(contentPadding).consumeWindowInsets(contentPadding).fillMaxSize(),
            contentPadding = PaddingValues(TownCrierSpacing.md),
            spacing = TownCrierSpacing.lg,
        ) {
            when (val content = state.content) {
                WebhookContent.Loading -> {
                    LoadingIndicator()
                }

                WebhookContent.LoadFailed -> {
                    key(state.failureCount) { LoadFailedSection(onRetry = onRetry) }
                }

                WebhookContent.Upsell -> {
                    UpsellSection(formActions.onOpenPage, onViewPlans = onViewPlans)
                }

                WebhookContent.Empty -> {
                    EditableSections(state, formActions)
                }

                is WebhookContent.Configured -> {
                    ConfiguredSections(
                        content.webhook,
                        state,
                        formActions,
                        onSendTest,
                        onRotateSecret,
                        onRemove,
                        onViewPlans,
                    )
                }
            }
            FeedbackSection(isBusy = state.isBusy, problem = state.problem, failureCount = state.failureCount)
        }
    }
}

@Composable
private fun ConfiguredSections(
    webhook: Webhook,
    state: WebhookUiState,
    formActions: WebhookFormActions,
    onSendTest: () -> Unit,
    onRotateSecret: () -> Unit,
    onRemove: () -> Unit,
    onViewPlans: (() -> Unit)?,
) {
    if (state.showsEditableForm) {
        EditableSections(state, formActions)
    } else {
        PausedSection(webhook, onViewPlans = onViewPlans)
    }
    StatusSection(webhook)
    ActionsSection(
        actions = state.actions,
        isBusy = state.isBusy,
        testResult = state.testResult,
        onSendTest = onSendTest,
        onRotateSecret = onRotateSecret,
        onRemove = onRemove,
    )
}

@Composable
private fun EditableSections(
    state: WebhookUiState,
    actions: WebhookFormActions,
) {
    FormSection(state, actions)
    SecretSection(state, actions)
}

@Composable
private fun RemoveWebhookDialog(
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.webhooks_remove_title)) },
        text = { Text(stringResource(R.string.webhooks_remove_message)) },
        confirmButton = {
            TextButton(onClick = onConfirm) {
                Text(stringResource(R.string.webhooks_remove), color = MaterialTheme.colorScheme.error)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text(stringResource(R.string.webhooks_cancel)) }
        },
    )
}

private val aPreviewWebhook =
    Webhook(
        url = "https://hooks.example.org/services/planning-alerts/a-rather-long-path-that-wraps",
        format = WebhookFormat.JSON,
        status = WebhookStatus.ACTIVE,
        disabledReason = null,
        isPaused = false,
        createdAt = Instant.EPOCH,
        lastSuccessAt = Instant.EPOCH,
        lastFailureAt = null,
        lastFailureReason = null,
        lastFailureStatus = null,
    )

@Composable
private fun PreviewScreen(state: WebhookUiState) {
    TownCrierTheme {
        WebhookScreen(state, {}, {}, WebhookFormActions(), {}, {}, {})
    }
}

@Preview(name = "configured")
@Preview(name = "configured dark 200%", uiMode = Configuration.UI_MODE_NIGHT_YES, fontScale = 2f)
@Composable
private fun WebhookConfiguredPreview() {
    PreviewScreen(
        WebhookUiState(
            content = WebhookContent.Configured(aPreviewWebhook),
            url = aPreviewWebhook.url,
            secret = SigningSecret("tcwh_0123456789012345678901234567890123456789012"),
        ),
    )
}

@Preview(name = "upsell")
@Composable
private fun WebhookUpsellPreview() {
    PreviewScreen(WebhookUiState(content = WebhookContent.Upsell))
}
