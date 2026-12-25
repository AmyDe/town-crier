package uk.towncrierapp.presentation.features.map

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.LocalAuthority
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.statusDisplay
import java.time.LocalDate

/** The disambiguation list a stacked (unsplittable) cluster tap opens; each row emits [onSelect]. */
@Composable
internal fun StackedApplicationsSheetContent(
    applications: List<PlanningApplication>,
    onSelect: (PlanningApplication) -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier.fillMaxWidth()) {
        Column(modifier = Modifier.semantics(mergeDescendants = true) {}.padding(TownCrierSpacing.md)) {
            Text(text = stringResource(R.string.map_stacked_title), style = MaterialTheme.typography.titleLarge)
            Text(
                text = stringResource(R.string.map_stacked_subtitle, applications.size),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        LazyColumn {
            items(applications, key = { it.id.value }) { application ->
                StackedApplicationRow(application = application, onClick = { onSelect(application) })
                HorizontalDivider(color = MaterialTheme.colorScheme.outlineVariant)
            }
        }
    }
}

@Composable
private fun StackedApplicationRow(
    application: PlanningApplication,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val spoken =
        stringResource(
            R.string.map_stacked_row_description,
            statusDisplay(application.status).label,
            application.reference,
            application.address,
        )
    val action = stringResource(R.string.map_stacked_row_action)
    Surface(
        modifier =
            modifier
                .fillMaxWidth()
                .clickable(onClickLabel = action, role = Role.Button, onClick = onClick)
                .clearAndSetSemantics {
                    contentDescription = spoken
                    role = Role.Button
                    onClick(label = action) {
                        onClick()
                        true
                    }
                },
    ) {
        Row(
            modifier = Modifier.padding(horizontal = TownCrierSpacing.md, vertical = TownCrierSpacing.sm),
            horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
            verticalAlignment = Alignment.Top,
        ) {
            Column(modifier = Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
                    val display = statusDisplay(application.status)
                    Text(text = display.label, style = MaterialTheme.typography.labelMedium, color = display.color)
                    Text(
                        text = application.reference,
                        style = MaterialTheme.typography.labelMedium,
                        color = MaterialTheme.colorScheme.onSurfaceVariant,
                    )
                }
                Text(text = application.description, style = MaterialTheme.typography.bodyMedium, maxLines = 2)
                Text(
                    text = application.address,
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                    maxLines = 1,
                )
            }
            Icon(
                imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
                contentDescription = null,
                modifier = Modifier.widthIn(min = TownCrierSpacing.md),
            )
        }
    }
}

private val previewApplications =
    listOf(
        PlanningApplication(
            id = PlanningApplicationId("42", "24/0001"),
            reference = "24/0001",
            authority = LocalAuthority(code = "42", name = "Camden"),
            status = ApplicationStatus.Permitted,
            receivedDate = LocalDate.of(2026, 1, 15),
            description = "Two-storey rear extension",
            address = "1 Example Street, Camden",
        ),
        PlanningApplication(
            id = PlanningApplicationId("42", "24/0002"),
            reference = "24/0002",
            authority = LocalAuthority(code = "42", name = "Camden"),
            status = ApplicationStatus.Undecided,
            receivedDate = LocalDate.of(2026, 2, 1),
            description = "Loft conversion with dormer window",
            address = "1 Example Street, Camden",
        ),
    )

@Preview(name = "light")
@Composable
private fun StackedApplicationsSheetContentPreview() {
    TownCrierTheme {
        StackedApplicationsSheetContent(applications = previewApplications, onSelect = {})
    }
}
