package uk.towncrierapp.presentation.features.settings

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.SectionHeader
import uk.towncrierapp.presentation.subscriptions.openSubscriptionManagement
import uk.towncrierapp.presentation.subscriptions.textRes

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun SubscriptionSection(
    state: SettingsUiState,
    onViewPlansClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val context = LocalContext.current
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        SectionHeader(stringResource(R.string.settings_subscription_header))
        ValueRow(label = stringResource(R.string.settings_current_plan_label)) {
            FlowRow(horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
                Text(
                    text = stringResource(tierLabelRes(state.subscriptionTier)),
                    style = MaterialTheme.typography.bodyLarge,
                )
                if (state.showsTrialBadge) {
                    Text(
                        text = stringResource(R.string.settings_trial_badge),
                        style = MaterialTheme.typography.labelLarge,
                        color = TownCrierTheme.colors.statusPending,
                    )
                }
                if (state.isLifetime) {
                    Text(
                        text = stringResource(R.string.settings_lifetime_badge),
                        style = MaterialTheme.typography.labelLarge,
                        color = TownCrierTheme.colors.statusPending,
                    )
                }
            }
        }
        if (state.canViewPlans) {
            TextButton(onClick = onViewPlansClick) { Text(stringResource(R.string.settings_view_plans)) }
        }
        if (state.canManageSubscription) {
            TextButton(onClick = {
                openSubscriptionManagement(context, state.playSubscriptionProductId)
            }) { Text(stringResource(R.string.settings_manage_subscription)) }
        }
        state.paymentNotice?.let { notice ->
            Text(
                text = stringResource(notice.textRes),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

private fun tierLabelRes(tier: SubscriptionTier): Int =
    when (tier) {
        SubscriptionTier.FREE -> R.string.settings_subscription_tier_free
        SubscriptionTier.PERSONAL -> R.string.settings_subscription_tier_personal
        SubscriptionTier.PRO -> R.string.settings_subscription_tier_pro
    }
