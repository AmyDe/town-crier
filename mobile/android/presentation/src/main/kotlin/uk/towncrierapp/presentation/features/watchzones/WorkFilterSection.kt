package uk.towncrierapp.presentation.features.watchzones

import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.SectionHeader

/**
 * The editor's trade filter row. A locked row shows its Pro state, and is only tappable when [onViewPlans] leads
 * somewhere. A row that is still loading is not tappable either.
 */
@Composable
internal fun WorkFilterSection(
    filter: WorkFilterState,
    onOpen: () -> Unit,
    modifier: Modifier = Modifier,
    onViewPlans: (() -> Unit)? = null,
) {
    val rowValue = filter.rowValue
    val onClick = if (filter.isLocked) onViewPlans else onOpen.takeUnless { rowValue == WorkFilterRowValue.Loading }
    val clickLabel =
        stringResource(if (filter.isLocked) R.string.trade_filters_plans_action else R.string.trade_filters_open_action)
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        SectionHeader(stringResource(R.string.trade_filters_title))
        Row(
            modifier =
                Modifier
                    .fillMaxWidth()
                    .heightIn(min = TownCrierSpacing.xxl)
                    .then(
                        if (onClick == null) {
                            Modifier.semantics(mergeDescendants = true) {}
                        } else {
                            Modifier.clickable(onClickLabel = clickLabel, role = Role.Button, onClick = onClick)
                        },
                    ).padding(vertical = TownCrierSpacing.xs),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.md),
        ) {
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = stringResource(R.string.trade_filters_title),
                    style = MaterialTheme.typography.bodyLarge,
                    color = MaterialTheme.colorScheme.onSurface,
                )
                Text(
                    text = workFilterRowText(rowValue),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
            Icon(
                imageVector = if (filter.isLocked) Icons.Filled.Lock else Icons.AutoMirrored.Filled.KeyboardArrowRight,
                contentDescription = null,
                tint =
                    if (filter.isLocked) {
                        MaterialTheme.colorScheme.primary
                    } else {
                        MaterialTheme.colorScheme.onSurfaceVariant
                    },
            )
        }
        if (filter.isLocked) {
            LockedFooter(hasStoredFilter = filter.hasStoredFilter)
        }
    }
}

@Composable
private fun LockedFooter(hasStoredFilter: Boolean) {
    Text(
        text =
            stringResource(
                if (hasStoredFilter) {
                    R.string.trade_filters_footer_locked_stored
                } else {
                    R.string.trade_filters_footer_locked
                },
            ),
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

@Composable
private fun workFilterRowText(value: WorkFilterRowValue): String =
    when (value) {
        WorkFilterRowValue.Pro -> stringResource(R.string.trade_filters_row_pro)
        WorkFilterRowValue.Loading -> stringResource(R.string.trade_filters_row_loading)
        WorkFilterRowValue.Unavailable -> stringResource(R.string.trade_filters_row_unavailable)
        is WorkFilterRowValue.Summary -> workFilterSummaryText(value.summary)
    }

@Composable
internal fun workFilterSummaryText(summary: WorkFilterSummary): String =
    when (summary) {
        WorkFilterSummary.AllApplications -> {
            stringResource(R.string.trade_filters_all)
        }

        is WorkFilterSummary.Picked -> {
            stringResource(R.string.trade_filters_picked, summary.count)
        }

        is WorkFilterSummary.Labels -> {
            val names = summary.shown.joinToString(", ")
            if (summary.more == 0) names else stringResource(R.string.trade_filters_more, names, summary.more)
        }
    }

@Preview(name = "Pro")
@Preview(name = "Pro, 200% font", fontScale = 2f)
@Composable
private fun WorkFilterSectionPreview() {
    TownCrierTheme {
        WorkFilterSection(
            filter =
                WorkFilterState(
                    isPro = true,
                    catalogState = WorkTagCatalogState.Failed,
                ),
            onOpen = {},
        )
    }
}

@Preview(name = "locked")
@Composable
private fun WorkFilterSectionLockedPreview() {
    TownCrierTheme {
        WorkFilterSection(filter = WorkFilterState(), onOpen = {})
    }
}
