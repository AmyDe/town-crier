package uk.towncrierapp.presentation.features.webhooks

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.relocation.BringIntoViewRequester
import androidx.compose.foundation.relocation.bringIntoViewRequester
import androidx.compose.foundation.text.selection.SelectionContainer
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
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import uk.towncrierapp.domain.webhooks.Webhook
import uk.towncrierapp.domain.webhooks.WebhookDelivery
import uk.towncrierapp.domain.webhooks.WebhookTestResult
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.noticeCard
import java.time.Instant
import java.time.ZoneId

@Composable
internal fun LoadingIndicator(modifier: Modifier = Modifier) {
    val loading = stringResource(R.string.webhooks_loading)
    Column(modifier = modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
        CircularProgressIndicator(modifier = Modifier.semantics { contentDescription = loading })
    }
}

@Composable
internal fun LoadFailedSection(
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier.fillMaxWidth()) {
        Text(text = stringResource(R.string.webhooks_error_load), style = MaterialTheme.typography.bodyLarge)
        TextButton(onClick = onRetry) { Text(stringResource(R.string.webhooks_try_again)) }
    }
}

@Composable
internal fun UpsellSection(modifier: Modifier = Modifier) {
    Column(modifier = modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.md)) {
        Text(
            text = stringResource(R.string.webhooks_upsell_heading),
            style = MaterialTheme.typography.titleLarge,
            modifier = Modifier.semantics { heading() },
        )
        Text(text = stringResource(R.string.webhooks_upsell_body), style = MaterialTheme.typography.bodyLarge)
        ExampleMessageCard()
        Footnote(stringResource(R.string.webhooks_upsell_footnote))
        DocsLink()
    }
}

@Composable
private fun ExampleMessageCard() {
    val title = stringResource(R.string.webhooks_upsell_example_title)
    val lines =
        listOf(
            stringResource(R.string.webhooks_upsell_example_new_home),
            stringResource(R.string.webhooks_upsell_example_decision),
            stringResource(R.string.webhooks_upsell_example_new_office),
        )
    val spoken =
        stringResource(R.string.webhooks_upsell_example_label) + ", " + (listOf(title) + lines).joinToString(". ")
    Column(
        modifier =
            Modifier
                .fillMaxWidth()
                .noticeCard()
                .padding(TownCrierSpacing.md)
                .clearAndSetSemantics { contentDescription = spoken },
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        Text(text = title, style = TownCrierTheme.bodyEmphasis)
        lines.forEach { Text(text = it, style = MaterialTheme.typography.bodyMedium) }
    }
}

@Composable
internal fun PausedSection(
    webhook: Webhook,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
        Text(text = stringResource(R.string.webhooks_paused), style = MaterialTheme.typography.bodyLarge)
        SelectionContainer { Text(text = webhook.url, style = TownCrierTheme.mono) }
        LabelledValue(
            label = stringResource(R.string.webhooks_format_label),
            value = stringResource(formatNameRes(webhook.format)),
        )
    }
}

@Composable
internal fun StatusSection(
    webhook: Webhook,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
        DeliveryState(webhook)
        if (webhook.delivery != WebhookDelivery.PAUSED) {
            val zone = ZoneId.systemDefault()
            LabelledValue(
                label = stringResource(R.string.webhooks_last_success_label),
                value = deliveryTimeText(webhook.lastSuccessAt, zone),
            )
            LabelledValue(
                label = stringResource(R.string.webhooks_last_failure_label),
                value = deliveryTimeText(webhook.lastFailureAt, zone),
            )
            webhook.lastFailureReason?.let {
                Footnote(lineText(failureReasonLine(it, webhook.lastFailureStatus)))
            }
        }
    }
}

@Composable
private fun DeliveryState(webhook: Webhook) {
    val (labelRes, color) =
        when (webhook.delivery) {
            WebhookDelivery.ACTIVE -> {
                R.string.webhooks_status_active to TownCrierTheme.colors.statusPermitted
            }

            WebhookDelivery.SWITCHED_OFF -> {
                R.string.webhooks_status_switched_off to TownCrierTheme.colors.statusRejected
            }

            WebhookDelivery.PAUSED -> {
                R.string.webhooks_status_paused to MaterialTheme.colorScheme.onSurfaceVariant
            }
        }
    LabelledValue(
        label = stringResource(R.string.webhooks_status_label),
        value = stringResource(labelRes),
        valueColor = color,
    )
    if (webhook.delivery == WebhookDelivery.SWITCHED_OFF) {
        Text(
            text = stringResource(switchedOffReasonRes(webhook.disabledReason)),
            style = MaterialTheme.typography.bodyMedium,
        )
    }
}

@Composable
private fun deliveryTimeText(
    instant: Instant?,
    zone: ZoneId,
): String = instant?.let { formatDeliveryTime(it, zone) } ?: stringResource(R.string.webhooks_none_yet)

@Composable
private fun LabelledValue(
    label: String,
    value: String,
    valueColor: Color = MaterialTheme.colorScheme.onSurfaceVariant,
) {
    // Wraps the value under its label when large text leaves no room beside it.
    FlowRow(
        modifier = Modifier.fillMaxWidth().semantics(mergeDescendants = true) {},
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.bodyLarge,
            modifier = Modifier.padding(end = TownCrierSpacing.md),
        )
        Text(text = value, style = TownCrierTheme.bodyEmphasis, color = valueColor)
    }
}

@Composable
internal fun ActionsSection(
    isPaused: Boolean,
    isBusy: Boolean,
    testResult: WebhookTestResult?,
    onSendTest: () -> Unit,
    onRotateSecret: () -> Unit,
    onRemove: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier.fillMaxWidth()) {
        // The server rejects a test or a rotation of a paused webhook.
        if (!isPaused) {
            ActionButton(R.string.webhooks_send_test, enabled = !isBusy, onClick = onSendTest)
            testResult?.let { TestResultRow(it) }
            ActionButton(R.string.webhooks_rotate_secret, enabled = !isBusy, onClick = onRotateSecret)
        }
        ActionButton(
            R.string.webhooks_remove,
            enabled = !isBusy,
            onClick = onRemove,
            color = MaterialTheme.colorScheme.error,
        )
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
private fun lineText(line: CopyLine): String =
    line.argument?.let { stringResource(line.res, it) } ?: stringResource(line.res)

@Composable
internal fun FeedbackSection(
    isBusy: Boolean,
    problem: WebhookProblem?,
    modifier: Modifier = Modifier,
) {
    if (!isBusy && problem == null) return
    Column(modifier = modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
        if (isBusy) CircularProgressIndicator()
        if (problem != null) {
            FeedbackRow(text = stringResource(problemMessageRes(problem)), isFailure = true, scrollKey = problem)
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
                .semantics(mergeDescendants = true) {},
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
