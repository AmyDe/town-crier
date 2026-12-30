package uk.towncrierapp.presentation.features.settings

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.subscriptions.PaymentNotice
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.SectionHeader

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun SubscriptionSection(
    state: SettingsUiState,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        SectionHeader(stringResource(R.string.settings_subscription_header))
        ValueRow(label = stringResource(R.string.settings_current_plan_label)) {
            FlowRow(horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
                Text(
                    text = stringResource(tierLabelRes(state.subscriptionTier)),
                    style = MaterialTheme.typography.bodyLarge,
                )
                if (state.isLifetime) {
                    Text(
                        text = stringResource(R.string.settings_lifetime_badge),
                        style = MaterialTheme.typography.labelLarge,
                        color = TownCrierTheme.colors.statusPending,
                    )
                }
            }
        }
        state.paymentNotice?.let { notice ->
            Text(
                text = stringResource(paymentNoticeRes(notice)),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

private fun paymentNoticeRes(notice: PaymentNotice): Int =
    when (notice) {
        PaymentNotice.WEBSITE -> R.string.settings_payment_notice_website
        PaymentNotice.APP_STORE -> R.string.settings_payment_notice_app_store
        PaymentNotice.ELSEWHERE -> R.string.payment_notice_elsewhere
    }

private fun tierLabelRes(tier: SubscriptionTier): Int =
    when (tier) {
        SubscriptionTier.FREE -> R.string.settings_subscription_tier_free
        SubscriptionTier.PERSONAL -> R.string.settings_subscription_tier_personal
        SubscriptionTier.PRO -> R.string.settings_subscription_tier_pro
    }
