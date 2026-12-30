package uk.towncrierapp.presentation.features.watchzones

import androidx.compose.material3.minimumInteractiveComponentSize
import androidx.compose.foundation.background
import androidx.compose.foundation.border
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
import androidx.compose.material.icons.filled.Info
import androidx.compose.material.icons.filled.Place
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SwipeToDismissBox
import androidx.compose.material3.SwipeToDismissBoxValue
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.rememberSwipeToDismissBoxState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.semantics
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
 * The watch-zones tab: list, swipe-to-delete with a confirmation, tap-to-edit, "+" to add (badged
 * when at quota), and the free-tier inline upsell card at cap. [onViewPlans] opens the plans; with none, the
 * upsells only inform. [notice] sits under the title, whatever state the list is in.
 */
@Composable
public fun WatchZonesRoute(
    viewModel: WatchZoneListViewModel,
    onZoneSelected: (WatchZone) -> Unit,
    onAddZone: () -> Unit,
    onSettingsClick: () -> Unit,
    modifier: Modifier = Modifier,
    onViewPlans: (() -> Unit)? = null,
    notice: @Composable () -> Unit = {},
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    state.pendingDelete?.let { zone ->
        DeleteZoneDialog(name = zone.name, onConfirm = viewModel::confirmDelete, onCancel = viewModel::cancelDelete)
    }
    if (state.isUpsellShown) {
        UpsellSheet(
            title = stringResource(R.string.watch_zone_quota_title),
            body = stringResource(R.string.watch_zone_quota_body),
            onDismiss = viewModel::dismissUpsell,
            onViewPlans =
                onViewPlans?.let { open ->
                    {
                        viewModel.dismissUpsell()
                        open()
                    }
                },
        )
    }
    WatchZoneListScreen(
        state = state,
        onZoneSelected = onZoneSelected,
        onDeleteZone = viewModel::requestDelete,
        onRetry = viewModel::load,
        onAddZoneClick = { if (state.canAddZone) onAddZone() else viewModel.showUpsell() },
        onViewPlansClick = onViewPlans,
        onSettingsClick = onSettingsClick,
        modifier = modifier,
        notice = notice,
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
    onViewPlansClick: (() -> Unit)?,
    onSettingsClick: () -> Unit,
    modifier: Modifier = Modifier,
    notice: @Composable () -> Unit = {},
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
                header = {
                    Column {
                        Masthead(title = stringResource(R.string.watch_zones_title))
                        notice()
                    }
                },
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
    onViewPlansClick: (() -> Unit)?,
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
                    ) { deleteAction ->
                        WatchZoneRow(
                            modifier = deleteAction,
                            zone = zone,
                            tradeFilterLine = state.tradeFilterLine(zone),
                            onClick = { onZoneSelected(zone) },
                            onViewPlans = onViewPlansClick,
                        )
                    }
                }
                if (state.showsFreeTierUpsell) {
                    item {
                        WatchZoneInlineUpsellCard(
                            modifier = Modifier.padding(horizontal = TownCrierSpacing.md),
                            onViewPlans = onViewPlansClick,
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
    content: @Composable (Modifier) -> Unit,
) {
    val currentOnDelete by rememberUpdatedState(onDelete)
    val dismissState =
        rememberSwipeToDismissBoxState(
            confirmValueChange = { value ->
                if (value == SwipeToDismissBoxValue.EndToStart) currentOnDelete()
                // The row never settles dismissed: it goes back while the dialog asks.
                false
            },
        )
    val deleteLabel = stringResource(R.string.watch_zone_delete_action)
    SwipeToDismissBox(
        state = dismissState,
        enableDismissFromStartToEnd = false,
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
                    contentDescription = null,
                    tint = MaterialTheme.colorScheme.onErrorContainer,
                )
            }
        },
        content = {
            // A screen reader can't swipe the row, so it gets the same action by name. It goes on the row's own node.
            content(
                Modifier.semantics {
                    customActions =
                        listOf(
                            CustomAccessibilityAction(deleteLabel) {
                                currentOnDelete()
                                true
                            },
                        )
                },
            )
        },
    )
}

@Composable
private fun DeleteZoneDialog(
    name: String,
    onConfirm: () -> Unit,
    onCancel: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onCancel,
        title = { Text(stringResource(R.string.watch_zone_delete_title)) },
        text = { Text(stringResource(R.string.watch_zone_delete_message, name)) },
        confirmButton = {
            TextButton(onClick = onConfirm) {
                Text(stringResource(R.string.watch_zone_delete_action), color = MaterialTheme.colorScheme.error)
            }
        },
        dismissButton = {
            TextButton(onClick = onCancel) { Text(stringResource(R.string.watch_zone_delete_cancel)) }
        },
    )
}

@Composable
private fun WatchZoneRow(
    zone: WatchZone,
    tradeFilterLine: TradeFilterLine?,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
    onViewPlans: (() -> Unit)? = null,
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
        ZonePreview(
            centre = zone.centre,
            radiusMetres = zone.radiusMetres,
            boundary = zone.boundary,
            modifier = Modifier.size(ROW_PREVIEW_SIZE),
        )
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
            if (zone.paused) {
                PausedZoneBadge(onViewPlans, modifier = Modifier.padding(top = TownCrierSpacing.xs))
            }
        }
        Icon(
            imageVector = Icons.AutoMirrored.Filled.KeyboardArrowRight,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

// The outlined stamp of the design language.
@Composable
private fun PausedZoneBadge(
    onViewPlans: (() -> Unit)?,
    modifier: Modifier = Modifier,
) {
    val color = TownCrierTheme.colors.statusWithdrawn
    val description = stringResource(R.string.watch_zone_paused_description)
    val plansLabel = stringResource(R.string.trade_filters_plans_action)
    Row(
        modifier =
            modifier
                .then(
                    if (onViewPlans == null) {
                        Modifier
                    } else {
                        Modifier
                            .minimumInteractiveComponentSize()
                            .clickable(onClickLabel = plansLabel, role = Role.Button, onClick = onViewPlans)
                    },
                ).border(PAUSED_BORDER, color, MaterialTheme.shapes.small)
                .padding(horizontal = TownCrierSpacing.sm, vertical = TownCrierSpacing.xs)
                .clearAndSetSemantics { contentDescription = description },
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs),
    ) {
        Icon(
            imageVector = Icons.Filled.Info,
            contentDescription = null,
            tint = color,
            modifier = Modifier.size(PAUSED_ICON_SIZE),
        )
        Text(
            text = stringResource(R.string.watch_zone_paused_badge).uppercase(),
            style = MaterialTheme.typography.labelMedium,
            color = color,
        )
    }
}

private val ROW_PREVIEW_SIZE = 56.dp
private val PAUSED_BORDER = 1.5.dp
private val PAUSED_ICON_SIZE = 14.dp
