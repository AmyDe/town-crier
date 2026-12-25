package uk.towncrierapp.presentation.features.notificationprefs

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.pluralStringResource
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import uk.towncrierapp.domain.notifications.NotificationPermissionStatus
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.components.SectionHeader

@Composable
internal fun SectionFooter(text: String) {
    Text(
        text = text,
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

@Composable
internal fun PermissionSection(
    permission: NotificationPermissionStatus?,
    onTurnOnClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val message =
        when (permission) {
            NotificationPermissionStatus.NOT_DETERMINED -> R.string.notification_prefs_permission_ask
            NotificationPermissionStatus.DENIED -> R.string.notification_prefs_permission_denied
            NotificationPermissionStatus.GRANTED, null -> return
        }
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        SectionHeader(stringResource(R.string.notification_prefs_title))
        Text(text = stringResource(message), style = MaterialTheme.typography.bodyLarge)
        if (permission == NotificationPermissionStatus.NOT_DETERMINED) {
            TextButton(onClick = onTurnOnClick) {
                Text(stringResource(R.string.notification_prefs_turn_on_button))
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun WatchZonesSection(
    zoneCount: Int?,
    isCounting: Boolean,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        SectionHeader(stringResource(R.string.notification_prefs_zones_label))
        FlowRow(
            modifier =
                Modifier
                    .fillMaxWidth()
                    .heightIn(min = TownCrierSpacing.xxl)
                    .clickable(role = Role.Button, onClick = onClick)
                    .padding(vertical = TownCrierSpacing.sm),
            horizontalArrangement = Arrangement.SpaceBetween,
        ) {
            Text(
                text = stringResource(R.string.notification_prefs_zones_label),
                style = MaterialTheme.typography.bodyLarge,
                modifier = Modifier.padding(end = TownCrierSpacing.md),
            )
            if (isCounting) {
                CircularProgressIndicator(modifier = Modifier.size(20.dp))
            } else if (zoneCount != null) {
                Text(
                    text = zoneCountText(zoneCount),
                    style = MaterialTheme.typography.bodyLarge,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        SectionFooter(stringResource(R.string.notification_prefs_zones_footer))
    }
}

@Composable
private fun zoneCountText(count: Int): String =
    if (count == 0) {
        stringResource(R.string.notification_prefs_no_zones)
    } else {
        pluralStringResource(R.plurals.notification_prefs_zone_count, count, count)
    }

@Composable
internal fun SystemSettingsSection(
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        TextButton(onClick = onClick) {
            Text(stringResource(R.string.notification_prefs_system_settings_button))
        }
        SectionFooter(stringResource(R.string.notification_prefs_system_settings_footer))
    }
}
