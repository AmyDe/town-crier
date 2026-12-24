package uk.towncrierapp.presentation.features.applicationdetail

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.AccountBalance
import androidx.compose.material.icons.filled.CalendarToday
import androidx.compose.material.icons.filled.Description
import androidx.compose.material.icons.filled.Place
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.TextStyle
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.DateDisplayFormatter
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.noticeCard

@Composable
internal fun FieldsCard(
    application: PlanningApplication,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier.fillMaxWidth().noticeCard().padding(TownCrierSpacing.md),
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        FieldRow(
            icon = Icons.Filled.Place,
            label = stringResource(R.string.application_detail_address_label),
            value = application.address,
        )
        HorizontalDivider()
        FieldRow(
            icon = Icons.Filled.Description,
            label = stringResource(R.string.application_detail_reference_label),
            value = application.reference,
            valueStyle = TownCrierTheme.mono,
        )
        HorizontalDivider()
        FieldRow(
            icon = Icons.Filled.AccountBalance,
            label = stringResource(R.string.application_detail_authority_label),
            value = application.authority.name,
        )
        HorizontalDivider()
        FieldRow(
            icon = Icons.Filled.CalendarToday,
            label = stringResource(R.string.application_detail_received_label),
            value = DateDisplayFormatter.format(application.receivedDate),
            valueStyle = TownCrierTheme.mono,
        )
    }
}

@Composable
private fun FieldRow(
    icon: ImageVector,
    label: String,
    value: String,
    modifier: Modifier = Modifier,
    valueStyle: TextStyle = MaterialTheme.typography.bodyMedium,
) {
    Row(
        modifier = modifier.fillMaxWidth().semantics(mergeDescendants = true) {},
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        Icon(imageVector = icon, contentDescription = null, tint = MaterialTheme.colorScheme.onSurfaceVariant)
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = label,
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(text = value, style = valueStyle)
        }
    }
}
