package uk.towncrierapp.presentation.features.map

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Bookmark
import androidx.compose.material.icons.filled.BookmarkBorder
import androidx.compose.material.icons.filled.Place
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.LocalAuthority
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.DateDisplayFormatter
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.ErrorNotice
import uk.towncrierapp.presentation.designsystem.components.PrimaryButton
import uk.towncrierapp.presentation.designsystem.components.StatusBadge
import uk.towncrierapp.presentation.designsystem.components.statusDisplay
import java.time.LocalDate

@Composable
internal fun ApplicationSummarySheetContent(
    application: PlanningApplication,
    isSaved: Boolean,
    onSaveToggleClick: (() -> Unit)?,
    onViewFullDetailsClick: () -> Unit,
    modifier: Modifier = Modifier,
    saveError: DomainError? = null,
) {
    Column(
        modifier =
            modifier.fillMaxWidth().verticalScroll(rememberScrollState()).padding(TownCrierSpacing.md),
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.md),
    ) {
        SummaryHeader(application = application, isSaved = isSaved, onSaveToggleClick = onSaveToggleClick)

        if (saveError != null && onSaveToggleClick != null) {
            // Trying again is tapping the bookmark again, which went back when the save failed.
            ErrorNotice(
                error = saveError,
                onRetry = onSaveToggleClick,
                modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
            )
        }

        Text(text = application.description, style = MaterialTheme.typography.titleMedium)

        Row(horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
            Icon(imageVector = Icons.Filled.Place, contentDescription = null)
            Text(
                text = application.address,
                modifier = Modifier.weight(1f),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }

        Text(
            text =
                stringResource(
                    R.string.map_summary_received_date,
                    DateDisplayFormatter.format(application.receivedDate),
                ),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )

        PrimaryButton(
            text = stringResource(R.string.map_summary_view_full_details),
            onClick = onViewFullDetailsClick,
        )
    }
}

@Composable
private fun SummaryHeader(
    application: PlanningApplication,
    isSaved: Boolean,
    onSaveToggleClick: (() -> Unit)?,
    modifier: Modifier = Modifier,
) {
    Row(
        modifier = modifier,
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        // Takes what the save button leaves, so large text wraps instead of pushing the button off.
        FlowRow(
            modifier = Modifier.weight(1f),
            horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
            verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs),
            itemVerticalAlignment = Alignment.CenterVertically,
        ) {
            val display = statusDisplay(application.status)
            StatusBadge(label = display.label, color = display.color, icon = display.icon)
            Text(
                text = application.reference,
                style = MaterialTheme.typography.labelMedium,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        if (onSaveToggleClick == null) return@Row
        IconButton(onClick = onSaveToggleClick) {
            Icon(
                imageVector = if (isSaved) Icons.Filled.Bookmark else Icons.Filled.BookmarkBorder,
                contentDescription =
                    stringResource(
                        if (isSaved) {
                            R.string.application_detail_unsave_content_description
                        } else {
                            R.string.application_detail_save_content_description
                        },
                    ),
            )
        }
    }
}

// Previews cannot see :domain's testFixtures from the main source set.
private val previewApplication =
    PlanningApplication(
        id = PlanningApplicationId("42", "24/0001"),
        reference = "24/0001",
        authority = LocalAuthority(code = "42", name = "Camden"),
        status = ApplicationStatus.Permitted,
        receivedDate = LocalDate.of(2026, 1, 15),
        description = "Two-storey rear extension with roof lantern",
        address = "1 Example Street, Camden, London",
    )

@Preview(name = "light")
@Composable
private fun ApplicationSummarySheetContentPreview() {
    TownCrierTheme {
        ApplicationSummarySheetContent(
            application = previewApplication,
            isSaved = true,
            onSaveToggleClick = {},
            onViewFullDetailsClick = {},
        )
    }
}
