package uk.towncrierapp.presentation.features.settings

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.selection.selectable
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.RadioButton
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import uk.towncrierapp.domain.auth.AuthMethod
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.Appearance
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.SectionHeader

@Composable
internal fun SettingsRow(
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    enabled: Boolean = true,
    trailing: @Composable () -> Unit = {},
) {
    Row(
        modifier =
            modifier
                .fillMaxWidth()
                .heightIn(min = TownCrierSpacing.xxl)
                .clickable(enabled = enabled, role = Role.Button, onClick = onClick)
                .padding(vertical = TownCrierSpacing.xs),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(text = label, style = MaterialTheme.typography.bodyLarge, modifier = Modifier.weight(1f))
        trailing()
    }
}

/** A label and its value, which drops to its own line when the two do not fit side by side. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ValueRow(
    label: String,
    modifier: Modifier = Modifier,
    value: @Composable () -> Unit,
) {
    FlowRow(
        modifier =
            modifier
                .fillMaxWidth()
                .semantics(mergeDescendants = true) {}
                .padding(vertical = TownCrierSpacing.xs),
        horizontalArrangement = Arrangement.SpaceBetween,
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs),
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.bodyLarge,
            modifier = Modifier.padding(end = TownCrierSpacing.md),
        )
        value()
    }
}

@Composable
private fun TextValueRow(
    label: String,
    value: String,
) {
    ValueRow(label = label) {
        Text(
            text = value,
            style = MaterialTheme.typography.bodyLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

@Composable
internal fun AccountSection(
    email: String?,
    name: String?,
    authMethod: AuthMethod?,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        SectionHeader(stringResource(R.string.settings_account_header))
        // Apple sign-in can give no email, so each row shows only if it has something to say.
        if (!email.isNullOrBlank()) TextValueRow(stringResource(R.string.settings_email_label), email)
        if (!name.isNullOrBlank()) TextValueRow(stringResource(R.string.settings_name_label), name)
        TextValueRow(
            label = stringResource(R.string.settings_signin_method_label),
            value = stringResource(authMethodLabelRes(authMethod)),
        )
    }
}

private fun authMethodLabelRes(authMethod: AuthMethod?): Int =
    when (authMethod) {
        AuthMethod.EMAIL_PASSWORD -> R.string.settings_signin_method_email_password
        AuthMethod.GOOGLE -> R.string.settings_signin_method_google
        AuthMethod.APPLE -> R.string.settings_signin_method_apple
        AuthMethod.UNKNOWN, null -> R.string.settings_signin_method_unknown
    }

/** All four appearance options are always visible — never a collapsed picker. */
@Composable
internal fun AppearanceSection(
    selected: Appearance,
    onSelected: (Appearance) -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        SectionHeader(stringResource(R.string.settings_appearance_header))
        AppearanceOptionRow(Appearance.System, R.string.settings_appearance_system, selected, onSelected)
        AppearanceOptionRow(Appearance.Light, R.string.settings_appearance_light, selected, onSelected)
        AppearanceOptionRow(Appearance.Dark, R.string.settings_appearance_dark, selected, onSelected)
        AppearanceOptionRow(Appearance.OledDark, R.string.settings_appearance_oled_dark, selected, onSelected)
    }
}

@Composable
private fun AppearanceOptionRow(
    option: Appearance,
    labelRes: Int,
    selected: Appearance,
    onSelected: (Appearance) -> Unit,
) {
    val isSelected = option == selected
    Row(
        modifier =
            Modifier
                .fillMaxWidth()
                .heightIn(min = TownCrierSpacing.xxl)
                .selectable(selected = isSelected, role = Role.RadioButton, onClick = { onSelected(option) })
                .padding(vertical = TownCrierSpacing.xs),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        RadioButton(selected = isSelected, onClick = null)
        Text(text = stringResource(labelRes), style = MaterialTheme.typography.bodyLarge)
    }
}

@Composable
internal fun NotificationsSection(
    onPreferencesClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        SectionHeader(stringResource(R.string.settings_notifications_header))
        SettingsRow(
            label = stringResource(R.string.settings_notification_preferences_row),
            onClick = onPreferencesClick,
        )
    }
}

// The View Plans and Manage Subscription rows arrive with Play Billing; until then there is nothing for them to do.
@Composable
internal fun SubscriptionSection(
    state: SettingsUiState,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        SectionHeader(stringResource(R.string.settings_subscription_header))
        ValueRow(label = stringResource(R.string.settings_current_plan_label)) {
            Row(horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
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
    }

private fun tierLabelRes(tier: SubscriptionTier): Int =
    when (tier) {
        SubscriptionTier.FREE -> R.string.settings_subscription_tier_free
        SubscriptionTier.PERSONAL -> R.string.settings_subscription_tier_personal
        SubscriptionTier.PRO -> R.string.settings_subscription_tier_pro
    }
