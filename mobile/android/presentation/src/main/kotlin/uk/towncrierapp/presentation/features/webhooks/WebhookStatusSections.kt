package uk.towncrierapp.presentation.features.webhooks

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.semantics
import uk.towncrierapp.domain.webhooks.Webhook
import uk.towncrierapp.domain.webhooks.WebhookDelivery
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.PrimaryButton
import java.time.Instant
import java.time.ZoneId

@Composable
internal fun PausedSection(
    webhook: Webhook,
    modifier: Modifier = Modifier,
    onViewPlans: (() -> Unit)? = null,
) {
    Column(modifier = modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
        Text(text = stringResource(R.string.webhooks_paused), style = MaterialTheme.typography.bodyLarge)
        if (onViewPlans != null) {
            PrimaryButton(text = stringResource(R.string.webhooks_view_plans), onClick = onViewPlans)
        }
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
