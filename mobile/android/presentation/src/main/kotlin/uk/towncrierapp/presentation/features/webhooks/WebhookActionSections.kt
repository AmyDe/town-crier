package uk.towncrierapp.presentation.features.webhooks

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.CheckCircle
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.key
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import uk.towncrierapp.domain.webhooks.WebhookTestResult
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.politeLiveRegion

@Composable
internal fun ActionsSection(
    actions: List<WebhookAction>,
    isBusy: Boolean,
    testResult: WebhookTestResult?,
    onSendTest: () -> Unit,
    onRotateSecret: () -> Unit,
    onRemove: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier.fillMaxWidth()) {
        actions.forEach { action ->
            when (action) {
                WebhookAction.SEND_TEST -> {
                    ActionButton(R.string.webhooks_send_test, enabled = !isBusy, onClick = onSendTest)
                    testResult?.let { TestResultRow(it) }
                }

                WebhookAction.ROTATE_SECRET -> {
                    ActionButton(R.string.webhooks_rotate_secret, enabled = !isBusy, onClick = onRotateSecret)
                }

                WebhookAction.REMOVE -> {
                    ActionButton(
                        R.string.webhooks_remove,
                        enabled = !isBusy,
                        onClick = onRemove,
                        color = MaterialTheme.colorScheme.error,
                    )
                }
            }
        }
    }
}

@Composable
private fun ActionButton(
    labelRes: Int,
    enabled: Boolean,
    onClick: () -> Unit,
    color: Color = Color.Unspecified,
) {
    TextButton(onClick = onClick, enabled = enabled, modifier = Modifier.heightIn(min = TownCrierSpacing.xxl)) {
        Text(text = stringResource(labelRes), color = if (enabled) color else Color.Unspecified)
    }
}

@Composable
private fun TestResultRow(result: WebhookTestResult) {
    val text = testResultLines(result).map { lineText(it) }.joinToString(" ")
    FeedbackRow(text = text, isFailure = !result.delivered, scrollKey = result)
}

@Composable
internal fun lineText(line: CopyLine): String =
    line.argument?.let { stringResource(line.res, it) } ?: stringResource(line.res)

@Composable
internal fun FeedbackSection(
    isBusy: Boolean,
    problem: WebhookProblem?,
    failureCount: Int,
    modifier: Modifier = Modifier,
) {
    if (!isBusy && problem == null) return
    Column(modifier = modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
        if (isBusy) CircularProgressIndicator()
        if (problem != null) {
            key(failureCount) {
                FeedbackRow(text = stringResource(problemMessageRes(problem)), isFailure = true, scrollKey = problem)
            }
        }
    }
}

/** An inline outcome, scrolled into view when [scrollKey] changes. */
@Composable
private fun FeedbackRow(
    text: String,
    isFailure: Boolean,
    scrollKey: Any,
) {
    val requester = remember { BringIntoViewRequester() }
    LaunchedEffect(scrollKey) { requester.bringIntoView() }
    val color = if (isFailure) TownCrierTheme.colors.statusRejected else TownCrierTheme.colors.statusPermitted
    Row(
        modifier =
            Modifier
                .fillMaxWidth()
                .bringIntoViewRequester(requester)
                .padding(vertical = TownCrierSpacing.xs)
                .politeLiveRegion(),
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        Icon(
            imageVector = if (isFailure) Icons.Filled.Warning else Icons.Filled.CheckCircle,
            contentDescription = null,
            tint = color,
        )
        Text(text = text, style = MaterialTheme.typography.bodyLarge, color = color, modifier = Modifier.weight(1f))
    }
}
