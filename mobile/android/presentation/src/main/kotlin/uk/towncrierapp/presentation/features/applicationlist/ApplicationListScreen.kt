package uk.towncrierapp.presentation.features.applicationlist

import android.content.res.Configuration
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.DoneAll
import androidx.compose.material.icons.filled.FilterList
import androidx.compose.material.icons.filled.FindInPage
import androidx.compose.material.icons.filled.Place
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.domain.applications.ApplicationFilter
import uk.towncrierapp.domain.applications.ApplicationSortOrder
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.WatchZone
import uk.towncrierapp.domain.watchzones.WatchZoneId
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.ApplicationRow
import uk.towncrierapp.presentation.designsystem.components.CapsuleChip
import uk.towncrierapp.presentation.designsystem.components.EmptyState
import uk.towncrierapp.presentation.designsystem.components.ErrorNotice
import uk.towncrierapp.presentation.designsystem.components.ErrorState
import uk.towncrierapp.presentation.designsystem.components.LargeZoneLoadingMessage
import uk.towncrierapp.presentation.designsystem.components.ListSkeleton
import uk.towncrierapp.presentation.designsystem.components.Masthead
import uk.towncrierapp.presentation.designsystem.contentWidth
import uk.towncrierapp.presentation.features.ScreenPhase

@Composable
public fun ApplicationListRoute(
    viewModel: ApplicationListViewModel,
    onApplicationSelected: (PlanningApplication) -> Unit,
    onAddZoneClick: () -> Unit,
    onSettingsClick: () -> Unit,
    modifier: Modifier = Modifier,
    banner: @Composable () -> Unit = {},
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    ApplicationListScreen(
        state = state,
        onZoneSelected = viewModel::selectZone,
        onSortSelected = viewModel::selectSort,
        onFilterSelected = viewModel::selectFilter,
        onItemVisible = viewModel::onItemVisible,
        onRefresh = viewModel::refresh,
        onRetry = viewModel::load,
        onRetryNextPage = viewModel::retryNextPage,
        onApplicationClick = { application ->
            viewModel.markAsRead(application)
            onApplicationSelected(application)
        },
        onMarkAllReadClick = viewModel::markAllRead,
        onAddZoneClick = onAddZoneClick,
        onSettingsClick = onSettingsClick,
        modifier = modifier,
        banner = banner,
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun ApplicationListScreen(
    state: ApplicationListUiState,
    onZoneSelected: (WatchZoneId) -> Unit,
    onSortSelected: (ApplicationSortOrder) -> Unit,
    onFilterSelected: (ApplicationFilter) -> Unit,
    onItemVisible: (Int) -> Unit,
    onRefresh: () -> Unit,
    onRetry: () -> Unit,
    onRetryNextPage: () -> Unit,
    onApplicationClick: (PlanningApplication) -> Unit,
    onMarkAllReadClick: () -> Unit,
    onAddZoneClick: () -> Unit,
    onSettingsClick: () -> Unit,
    modifier: Modifier = Modifier,
    banner: @Composable () -> Unit = {},
) {
    Scaffold(
        modifier = modifier,
        topBar = {
            ApplicationListTopBar(
                canMarkAllRead = state.canMarkAllRead,
                sort = state.sort,
                availableSorts = state.availableSorts,
                onMarkAllReadClick = onMarkAllReadClick,
                onSortSelected = onSortSelected,
                onSettingsClick = onSettingsClick,
            )
        },
    ) { contentPadding ->
        // Above the phase switch, so that a chip row keeps its place while the list reloads.
        val zoneChips = rememberLazyListState()
        val filterChips = rememberLazyListState()
        PullToRefreshBox(
            isRefreshing = state.isRefreshing,
            onRefresh = onRefresh,
            modifier = Modifier.padding(contentPadding).fillMaxSize(),
            contentAlignment = Alignment.TopCenter,
        ) {
            ApplicationListBody(
                state = state,
                header = {
                    Column {
                        banner()
                        ApplicationListHeader(state, zoneChips, filterChips, onZoneSelected, onFilterSelected)
                    }
                },
                onItemVisible = onItemVisible,
                onApplicationClick = onApplicationClick,
                onRetry = onRetry,
                onRetryNextPage = onRetryNextPage,
                onAddZoneClick = onAddZoneClick,
                modifier = Modifier.contentWidth().fillMaxHeight(),
            )
        }
    }
}

@Composable
private fun ApplicationListHeader(
    state: ApplicationListUiState,
    zoneChips: LazyListState,
    filterChips: LazyListState,
    onZoneSelected: (WatchZoneId) -> Unit,
    onFilterSelected: (ApplicationFilter) -> Unit,
) {
    Column {
        Masthead(title = stringResource(R.string.applications_title))
        if (state.zones.isNotEmpty()) {
            if (state.zones.size > 1) {
                ZoneChipsRow(
                    zones = state.zones,
                    selectedZoneId = state.selectedZoneId,
                    onZoneSelected = onZoneSelected,
                    listState = zoneChips,
                    modifier = Modifier.padding(top = TownCrierSpacing.sm),
                )
            }
            FilterChipsRow(
                filter = state.filter,
                unreadCount = state.unreadCount,
                showsUnreadChip = state.showsUnreadChip,
                onFilterSelected = onFilterSelected,
                listState = filterChips,
                modifier = Modifier.padding(vertical = TownCrierSpacing.sm),
            )
        }
        if (state.showsLargeZoneLoadingMessage) {
            LargeZoneLoadingMessage(modifier = Modifier.fillMaxWidth().padding(horizontal = TownCrierSpacing.md))
        }
    }
}

@Composable
private fun ApplicationListBody(
    state: ApplicationListUiState,
    header: @Composable () -> Unit,
    onItemVisible: (Int) -> Unit,
    onApplicationClick: (PlanningApplication) -> Unit,
    onRetry: () -> Unit,
    onRetryNextPage: () -> Unit,
    onAddZoneClick: () -> Unit,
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
            ApplicationListEmpty(state.emptyState, header, onAddZoneClick, modifier)
        }

        ScreenPhase.Content -> {
            ApplicationsList(
                state = state,
                header = header,
                onItemVisible = onItemVisible,
                onApplicationClick = onApplicationClick,
                onRetry = onRetry,
                onRetryNextPage = onRetryNextPage,
                modifier = modifier,
            )
        }
    }
}

@Composable
private fun ApplicationListEmpty(
    emptyState: ApplicationListEmptyState,
    header: @Composable () -> Unit,
    onAddZoneClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    when (emptyState) {
        ApplicationListEmptyState.NoZones -> {
            EmptyState(
                icon = Icons.Filled.Place,
                title = stringResource(R.string.applications_no_zones_title),
                message = stringResource(R.string.applications_no_zones_message),
                modifier = modifier,
                header = header,
                actionLabel = stringResource(R.string.applications_no_zones_cta),
                onAction = onAddZoneClick,
            )
        }

        ApplicationListEmptyState.NoApplications -> {
            EmptyState(
                icon = Icons.Filled.FindInPage,
                title = stringResource(R.string.applications_empty_title),
                message = stringResource(R.string.applications_empty_message),
                modifier = modifier,
                header = header,
            )
        }

        ApplicationListEmptyState.NoMatches -> {
            EmptyState(
                icon = Icons.Filled.FilterList,
                title = stringResource(R.string.applications_no_matches_title),
                message = stringResource(R.string.applications_no_matches_message),
                modifier = modifier,
                header = header,
            )
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ApplicationListTopBar(
    canMarkAllRead: Boolean,
    sort: ApplicationSortOrder,
    availableSorts: List<ApplicationSortOrder>,
    onMarkAllReadClick: () -> Unit,
    onSortSelected: (ApplicationSortOrder) -> Unit,
    onSettingsClick: () -> Unit,
) {
    TopAppBar(
        // The Masthead is the title.
        title = {},
        actions = {
            if (canMarkAllRead) {
                IconButton(onClick = onMarkAllReadClick) {
                    Icon(
                        imageVector = Icons.Filled.DoneAll,
                        contentDescription = stringResource(R.string.applications_mark_all_read),
                    )
                }
            }
            SortMenu(currentSort = sort, availableSorts = availableSorts, onSortSelected = onSortSelected)
            IconButton(onClick = onSettingsClick) {
                Icon(
                    imageVector = Icons.Filled.Settings,
                    contentDescription = stringResource(R.string.settings_content_description),
                )
            }
        },
    )
}

@Composable
private fun ApplicationsList(
    state: ApplicationListUiState,
    header: @Composable () -> Unit,
    onItemVisible: (Int) -> Unit,
    onApplicationClick: (PlanningApplication) -> Unit,
    onRetry: () -> Unit,
    onRetryNextPage: () -> Unit,
    modifier: Modifier = Modifier,
) {
    LazyColumn(
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
        contentPadding = PaddingValues(bottom = TownCrierSpacing.sm),
    ) {
        item { header() }
        state.error?.let { error ->
            item { ErrorNotice(error = error, onRetry = onRetry) }
        }
        itemsIndexed(state.applications, key = { _, application -> application.id.value }) { index, application ->
            // Hand-rolled prefetch (deliberately no Paging 3); keyed on the cursor so a fresh first page re-arms it.
            LaunchedEffect(index, state.nextCursor) { onItemVisible(index) }
            ApplicationRow(
                application = application,
                onClick = { onApplicationClick(application) },
                modifier = Modifier.padding(horizontal = TownCrierSpacing.md),
            )
        }
        state.nextPageError?.let { error ->
            item { ErrorNotice(error = error, onRetry = onRetryNextPage) }
        }
        if (state.isLoadingMore) {
            item {
                Box(
                    modifier = Modifier.fillMaxWidth().padding(TownCrierSpacing.md),
                    contentAlignment = Alignment.Center,
                ) {
                    CircularProgressIndicator()
                }
            }
        }
    }
}

@Composable
private fun ZoneChipsRow(
    zones: List<WatchZone>,
    selectedZoneId: WatchZoneId?,
    onZoneSelected: (WatchZoneId) -> Unit,
    listState: LazyListState,
    modifier: Modifier = Modifier,
) {
    LazyRow(
        state = listState,
        modifier = modifier,
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
        contentPadding = PaddingValues(horizontal = TownCrierSpacing.md),
    ) {
        items(zones, key = { it.id.value }) { zone ->
            CapsuleChip(label = zone.name, selected = zone.id == selectedZoneId, onClick = { onZoneSelected(zone.id) })
        }
    }
}

// Previews cannot see :domain's testFixtures from the main source set.
private val previewZone =
    WatchZone(id = WatchZoneId("wz-1"), name = "Home", centre = Coordinate(51.5074, -0.1278), radiusMetres = 500.0)

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun ApplicationListScreenEmptyPreview() {
    TownCrierTheme {
        ApplicationListScreen(
            state =
                ApplicationListUiState(
                    zones = listOf(previewZone),
                    selectedZoneId = previewZone.id,
                    isLoading = false,
                ),
            onZoneSelected = {},
            onSortSelected = {},
            onFilterSelected = {},
            onItemVisible = {},
            onRefresh = {},
            onRetry = {},
            onRetryNextPage = {},
            onApplicationClick = {},
            onMarkAllReadClick = {},
            onAddZoneClick = {},
            onSettingsClick = {},
        )
    }
}

@Preview(name = "no zones")
@Composable
private fun ApplicationListScreenNoZonesPreview() {
    TownCrierTheme {
        ApplicationListScreen(
            state = ApplicationListUiState(isLoading = false),
            onZoneSelected = {},
            onSortSelected = {},
            onFilterSelected = {},
            onItemVisible = {},
            onRefresh = {},
            onRetry = {},
            onRetryNextPage = {},
            onApplicationClick = {},
            onMarkAllReadClick = {},
            onAddZoneClick = {},
            onSettingsClick = {},
        )
    }
}
