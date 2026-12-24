package uk.towncrierapp.presentation.features.map

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.runtime.Composable
import androidx.compose.ui.res.stringResource
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.wireValue
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.components.CapsuleChip

@Composable
internal fun ZonePickerRow(
    zones: List<WatchZone>,
    selectedZone: WatchZone?,
    onZoneSelected: (WatchZone) -> Unit,
) {
    LazyRow(
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
        contentPadding = PaddingValues(horizontal = TownCrierSpacing.md, vertical = TownCrierSpacing.sm),
    ) {
        items(zones, key = { it.id.value }) { zone ->
            CapsuleChip(label = zone.name, selected = zone.id == selectedZone?.id, onClick = { onZoneSelected(zone) })
        }
    }
}

/** `null` represents "All" — the map has no unread filter, only All|Status. */
private val STATUS_FILTER_OPTIONS: List<ApplicationStatus?> =
    listOf(
        null,
        ApplicationStatus.Undecided,
        ApplicationStatus.Permitted,
        ApplicationStatus.Conditions,
        ApplicationStatus.Rejected,
        ApplicationStatus.Withdrawn,
        ApplicationStatus.Appealed,
    )

@Composable
internal fun StatusFilterRow(
    selected: ApplicationStatus?,
    onSelected: (ApplicationStatus?) -> Unit,
) {
    LazyRow(
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
        contentPadding = PaddingValues(horizontal = TownCrierSpacing.md, vertical = TownCrierSpacing.sm),
    ) {
        items(STATUS_FILTER_OPTIONS, key = { it?.wireValue ?: "All" }) { status ->
            CapsuleChip(
                label = statusFilterLabel(status),
                selected = status == selected,
                onClick = { onSelected(status) },
            )
        }
    }
}

@Composable
private fun statusFilterLabel(status: ApplicationStatus?): String =
    when (status) {
        null -> stringResource(R.string.map_status_filter_all)
        ApplicationStatus.Undecided -> stringResource(R.string.application_status_pending)
        ApplicationStatus.Permitted -> stringResource(R.string.application_status_permitted)
        ApplicationStatus.Conditions -> stringResource(R.string.application_status_conditions)
        ApplicationStatus.Rejected -> stringResource(R.string.application_status_rejected)
        ApplicationStatus.Withdrawn -> stringResource(R.string.application_status_withdrawn)
        ApplicationStatus.Appealed -> stringResource(R.string.application_status_appealed)
        else -> status.wireValue
    }
