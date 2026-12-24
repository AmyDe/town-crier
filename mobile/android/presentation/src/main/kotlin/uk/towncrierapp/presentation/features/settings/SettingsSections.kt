package uk.towncrierapp.presentation.features.settings

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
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
import uk.towncrierapp.domain.auth.AuthMethod
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.Appearance
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.components.SectionHeader

@Composable
internal fun SettingsRow(
    label: String,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    trailing: @Composable () -> Unit = {},
) {
    Row(
        modifier =
            modifier
                .fillMaxWidth()
                .heightIn(min = TownCrierSpacing.xxl)
                .clickable(role = Role.Button, onClick = onClick)
                .padding(vertical = TownCrierSpacing.xs),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(text = label, style = MaterialTheme.typography.bodyLarge, modifier = Modifier.weight(1f))
        trailing()
    }
}

@Composable
internal fun AccountSection(
    email: String?,
    authMethod: AuthMethod?,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        SectionHeader(stringResource(R.string.settings_account_header))
        // email may legitimately be blank (Sign in with Apple grants no email
        // scope) — render gracefully by simply omitting the row rather than
        // showing an empty line.
        if (!email.isNullOrBlank()) {
            Text(text = email, style = MaterialTheme.typography.bodyLarge)
        }
        Text(
            text = stringResource(authMethodLabelRes(authMethod)),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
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
internal fun NotificationPreferencesRow(
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    SettingsRow(
        label = stringResource(R.string.settings_notification_preferences_row),
        onClick = onClick,
        modifier = modifier,
    )
}

@Composable
internal fun WebhooksSection(
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        SectionHeader(stringResource(R.string.webhooks_title))
        SettingsRow(label = stringResource(R.string.webhooks_title), onClick = onClick)
    }
}

@Composable
internal fun SubscriptionSection(
    tier: SubscriptionTier,
    onManageSubscriptionClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        SectionHeader(stringResource(R.string.settings_subscription_header))
        Text(text = stringResource(tierLabelRes(tier)), style = MaterialTheme.typography.bodyLarge)
        SettingsRow(
            label = stringResource(R.string.settings_subscription_manage_row),
            onClick = onManageSubscriptionClick,
        )
    }
}

private fun tierLabelRes(tier: SubscriptionTier): Int =
    when (tier) {
        SubscriptionTier.FREE -> R.string.settings_subscription_tier_free
        SubscriptionTier.PERSONAL -> R.string.settings_subscription_tier_personal
        SubscriptionTier.PRO -> R.string.settings_subscription_tier_pro
    }
