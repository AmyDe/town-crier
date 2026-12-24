package uk.towncrierapp.presentation.features.watchzones

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.sizeIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.KeyboardArrowRight
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.Place
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SwipeToDismissBox
import androidx.compose.material3.SwipeToDismissBoxValue
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.rememberSwipeToDismissBoxState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.EmptyState
import uk.towncrierapp.presentation.designsystem.components.ErrorNotice
import uk.towncrierapp.presentation.designsystem.components.ErrorState
import uk.towncrierapp.presentation.designsystem.components.ListSkeleton
import uk.towncrierapp.presentation.designsystem.components.Masthead
import uk.towncrierapp.presentation.designsystem.components.UpgradeBadge
import uk.towncrierapp.presentation.designsystem.contentWidth
import uk.towncrierapp.presentation.designsystem.noticeCard
import uk.towncrierapp.presentation.features.ScreenPhase

/**
 * The watch-zones tab: list, swipe-to-delete, tap-to-edit, "+" to add (badged
 * when at quota), and the free-tier inline upsell card at cap.
 */
@Composable
public fun WatchZonesRoute(
    viewModel: WatchZoneListViewModel,
    onZoneSelected: (WatchZone) -> Unit,
    onAddZone: () -> Unit,
    onSettingsClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    WatchZoneListScreen(
        state = state,
        onZoneSelected = onZoneSelected,
        onDeleteZone = viewModel::deleteZone,
        onRetry = viewModel::load,
        onAddZoneClick = { if (state.canAddZone) onAddZone() },
        onViewPlansClick = { /* no-op until the paywall ships */ },
        onSettingsClick = onSettingsClick,
        modifier = modifier,
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun WatchZoneListScreen(
    state: WatchZoneListUiState,
    onZoneSelected: (WatchZone) -> Unit,
    onDeleteZone: (WatchZone) -> Unit,
    onRetry: () -> Unit,
    onAddZoneClick: () -> Unit,
    onViewPlansClick: () -> Unit,
    onSettingsClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Scaffold(
        modifier = modifier,
        topBar = {
            WatchZoneListTopBar(
                showUpgradeBadge = state.showUpgradeBadge,
                onAddZoneClick = onAddZoneClick,
                onSettingsClick = onSettingsClick,
            )
        },
    ) { contentPadding ->
        Box(
            modifier = Modifier.padding(contentPadding).fillMaxSize(),
            contentAlignment = Alignment.TopCenter,
        ) {
            WatchZoneListBody(
                state = state,
                header = { Masthead(title = stringResource(R.string.watch_zones_title)) },
                onZoneSelected = onZoneSelected,
                onDeleteZone = onDeleteZone,
                onRetry = onRetry,
                onAddZoneClick = onAddZoneClick,
                onViewPlansClick = onViewPlansClick,
                modifier = Modifier.contentWidth().fillMaxHeight(),
            )
        }
    }
}

@Composable
private fun WatchZoneListBody(
    state: WatchZoneListUiState,
    header: @Composable () -> Unit,
    onZoneSelected: (WatchZone) -> Unit,
    onDeleteZone: (WatchZone) -> Unit,
    onRetry: () -> Unit,
    onAddZoneClick: () -> Unit,
    onViewPlansClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    when (val phase = state.phase) {
        ScreenPhase.Loading -> {
            ListSkeleton(modifier = modifier, header = header)
        }

        is ScreenPhase.Failed -> {
            ErrorState(error = phase.error, onRetry = onRetry, modifier = modifier, header = header)
        }

        ScreenPhase.Empty -> {
            EmptyState(
                icon = Icons.Filled.Place,
                title = stringResource(R.string.watch_zones_empty_title),
                message = stringResource(R.string.watch_zones_empty_message),
                modifier = modifier,
                header = header,
                actionLabel = stringResource(R.string.watch_zones_empty_cta),
                onAction = onAddZoneClick,
            )
        }

        ScreenPhase.Content -> {
            LazyColumn(
                modifier = modifier,
                verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
                contentPadding = PaddingValues(bottom = TownCrierSpacing.sm),
            ) {
                item { header() }
                state.error?.let { error ->
                    item { ErrorNotice(error = error, onRetry = onRetry) }
                }
                items(state.zones, key = { it.id.value }) { zone ->
                    SwipeToDeleteRow(
                        onDelete = { onDeleteZone(zone) },
                        modifier = Modifier.padding(horizontal = TownCrierSpacing.md),
                    ) {
                        WatchZoneRow(
                            zone = zone,
                            tradeFilterLine = state.tradeFilterLine(zone),
                            onClick = { onZoneSelected(zone) },
                        )
                    }
                }
                if (state.showsFreeTierUpsell) {
                    item {
                        WatchZoneInlineUpsellCard(
                            onViewPlans = onViewPlansClick,
                            modifier = Modifier.padding(horizontal = TownCrierSpacing.md),
                        )
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun WatchZoneListTopBar(
    showUpgradeBadge: Boolean,
    onAddZoneClick: () -> Unit,
    onSettingsClick: () -> Unit,
) {
    TopAppBar(
        // The Masthead is the title.
        title = {},
        actions = {
            if (showUpgradeBadge) {
                // Not an IconButton: its fixed 40dp content box wraps the badge label.
                Box(
                    modifier =
                        Modifier
                            .sizeIn(minWidth = TownCrierSpacing.xxl, minHeight = TownCrierSpacing.xxl)
                            .clickable(role = Role.Button, onClick = onAddZoneClick)
                            .padding(horizontal = TownCrierSpacing.md, vertical = TownCrierSpacing.sm),
                    contentAlignment = Alignment.Center,
                ) {
                    UpgradeBadge()
                }
            } else {
                IconButton(onClick = onAddZoneClick) {
                    Icon(
                        imageVector = Icons.Filled.Add,
                        contentDescription = stringResource(R.string.watch_zones_add_content_description),
                    )
                }
            }
            IconButton(onClick = onSettingsClick) {
                Icon(
                    imageVector = Icons.Filled.Settings,
                    contentDescription = stringResource(R.string.settings_content_description),
                )
            }
        },
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun SwipeToDeleteRow(
    onDelete: () -> Unit,
    modifier: Modifier = Modifier,
    content: @Composable () -> Unit,
) {
    val dismissState =
        rememberSwipeToDismissBoxState(
            confirmValueChange = { value ->
                val dismissed = value == SwipeToDismissBoxValue.EndToStart || value == SwipeToDismissBoxValue.StartToEnd
                if (dismissed) onDelete()
                // Never settle dismissed: a saved dismissed state would hide the row if the delete failed.
                false
            },
        )
    SwipeToDismissBox(
        state = dismissState,
        modifier = modifier,
        backgroundContent = {
            Box(
                modifier =
                    Modifier
                        .fillMaxSize()
                        .background(MaterialTheme.colorScheme.errorContainer)
                        .padding(horizontal = TownCrierSpacing.md),
                contentAlignment = Alignment.CenterEnd,
            ) {
                Icon(
                    imageVector = Icons.Filled.Delete,
                    contentDescription = stringResource(R.string.watch_zones_delete_content_description),
                    tint = MaterialTheme.colorScheme.onErrorContainer,
                )
            }
        },
        content = { content() },
    )
}

@Composable
private fun WatchZoneRow(
    zone: WatchZone,
    tradeFilterLine: TradeFilterLine?,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Row(
        modifier =
            modifier
                .fillMaxWidth()
                .noticeCard()
                .clickable(onClick = onClick)
                .padding(horizontal = TownCrierSpacing.md, vertical = TownCrierSpacing.sm),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.md),
    ) {
        val boundary = zone.boundary
        if (boundary != null) {
            ZoneBoundaryThumbnail(boundary = boundary, modifier = Modifier.size(56.dp))
        } else {
            ZoneMapPlaceholder(modifier = Modifier.size(56.dp))
        }
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = RadiusFormatter.format(zone.radiusMetres),
                style = TownCrierTheme.mono,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(text = zone.name, style = MaterialTheme.typography.titleMedium)
            tradeFilterLine?.let { line ->
                Text(
                    text =
                        stringResource(
                            if (line.isOff) R.string.trade_filters_list_line_off else R.string.trade_filters_list_line,
                            workFilterSummaryText(line.summary),
                        ),
                    style = MaterialTheme.typography.bodySmall,
                    color = MaterialTheme.colorScheme.onSurfaceVariant,
                )
            }
        }
        Icon(
            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

/** Static map-preview box used by the zone list row and the editor. */
@Composable
internal fun ZoneMapPlaceholder(modifier: Modifier = Modifier) {
    Box(
        modifier =
            modifier
                .background(MaterialTheme.colorScheme.surfaceContainerHigh, shape = MaterialTheme.shapes.small),
        contentAlignment = Alignment.Center,
    ) {
        Icon(
            imageVector = Icons.Filled.Place,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}
