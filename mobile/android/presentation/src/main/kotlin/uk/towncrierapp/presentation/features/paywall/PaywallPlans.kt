package uk.towncrierapp.presentation.features.paywall

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.size
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import uk.towncrierapp.domain.subscriptions.SubscriptionPeriod
import uk.towncrierapp.domain.subscriptions.SubscriptionProduct
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.components.FormColumn
import uk.towncrierapp.presentation.designsystem.components.politeLiveRegion
import uk.towncrierapp.presentation.errors.errorMessageText
import uk.towncrierapp.presentation.subscriptions.textRes

/** What the paywall's controls do. */
internal data class PaywallActions(
    val onRetry: () -> Unit,
    val onSelectPeriod: (SubscriptionPeriod) -> Unit,
    val onBuy: (SubscriptionProduct) -> Unit,
    val onRestore: () -> Unit,
)

@Composable
internal fun PaywallHeader(modifier: Modifier = Modifier) {
    Column(
        modifier = modifier.fillMaxWidth(),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        Icon(
            imageVector = Icons.Filled.Notifications,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.primary,
            modifier = Modifier.size(TownCrierSpacing.xxl),
        )
        Text(
            text = stringResource(R.string.paywall_title),
            style = MaterialTheme.typography.headlineMedium,
            textAlign = TextAlign.Center,
            modifier = Modifier.semantics { heading() },
        )
        Text(
            text = stringResource(R.string.paywall_subtitle),
            style = MaterialTheme.typography.bodyLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
        )
    }
}

@Composable
internal fun PaywallPlans(
    state: PaywallUiState,
    actions: PaywallActions,
    modifier: Modifier = Modifier,
) {
    FormColumn(modifier = modifier) {
        PaywallHeader()
        PaywallNotices(state)
        state.personal.forEach { card -> PersonalPlanCard(card, state.isBusy, actions.onBuy) }
        state.selectedPro?.let { card -> ProPlanCard(state, card, actions) }
        RestoreButton(state, actions.onRestore, Modifier.fillMaxWidth())
    }
}

@Composable
private fun PaywallNotices(state: PaywallUiState) {
    val notices =
        listOfNotNull(
            state.notice?.let { stringResource(it.textRes) },
            stringResource(R.string.error_message_purchase_pending).takeIf { state.isPurchasePending },
            stringResource(R.string.paywall_plan_change_scheduled).takeIf { state.isPlanChangeScheduled },
            stringResource(R.string.paywall_selling_unavailable).takeIf { state.isSellingUnavailable },
        )
    notices.forEach { notice ->
        Text(
            text = notice,
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            modifier = Modifier.politeLiveRegion(),
        )
    }
    state.error?.let { error ->
        Text(
            text = errorMessageText(error),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.error,
            modifier = Modifier.politeLiveRegion(),
        )
    }
}

@Composable
internal fun RestoreButton(
    state: PaywallUiState,
    onRestore: () -> Unit,
    modifier: Modifier = Modifier,
) {
    TextButton(onClick = onRestore, enabled = !state.isBusy, modifier = modifier) {
        Text(stringResource(R.string.paywall_restore))
    }
}
