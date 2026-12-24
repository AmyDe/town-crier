package uk.towncrierapp.presentation.features.saved

import android.content.res.Configuration
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListState
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.rememberLazyListState
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.BookmarkBorder
import androidx.compose.material.icons.filled.FilterList
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.ApplicationRow
import uk.towncrierapp.presentation.designsystem.components.CapsuleChip
import uk.towncrierapp.presentation.designsystem.components.EmptyState
import uk.towncrierapp.presentation.designsystem.components.ErrorNotice
import uk.towncrierapp.presentation.designsystem.components.ErrorState
import uk.towncrierapp.presentation.designsystem.components.ListSkeleton
import uk.towncrierapp.presentation.designsystem.components.Masthead
import uk.towncrierapp.presentation.designsystem.contentWidth
import uk.towncrierapp.presentation.features.ScreenPhase

/** Tapping a row hands the already-cached [PlanningApplication] to the caller so detail renders instantly. */
@Composable
public fun SavedListRoute(
    viewModel: SavedListViewModel,
    onApplicationSelected: (PlanningApplication) -> Unit,
    onSettingsClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    SavedListScreen(
        state = state,
        onFilterSelected = viewModel::selectFilter,
        onRefresh = viewModel::refresh,
        onRetry = viewModel::load,
        onApplicationClick = onApplicationSelected,
        onSettingsClick = onSettingsClick,
        modifier = modifier,
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun SavedListScreen(
    state: SavedListUiState,
    onFilterSelected: (ApplicationStatus?) -> Unit,
    onRefresh: () -> Unit,
    onRetry: () -> Unit,
    onApplicationClick: (PlanningApplication) -> Unit,
    onSettingsClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Scaffold(
        modifier = modifier,
        topBar = {
            TopAppBar(
                // The Masthead is the title.
                title = {},
                actions = {
                    IconButton(onClick = onSettingsClick) {
                        Icon(
                            imageVector = Icons.Filled.Settings,
                            contentDescription = stringResource(R.string.settings_content_description),
                        )
                    }
                },
            )
        },
    ) { contentPadding ->
        SavedListContent(
            state = state,
            onFilterSelected = onFilterSelected,
            onRefresh = onRefresh,
            onRetry = onRetry,
            onApplicationClick = onApplicationClick,
            modifier = Modifier.padding(contentPadding).fillMaxSize(),
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun SavedListContent(
    state: SavedListUiState,
    onFilterSelected: (ApplicationStatus?) -> Unit,
    onRefresh: () -> Unit,
    onRetry: () -> Unit,
    onApplicationClick: (PlanningApplication) -> Unit,
    modifier: Modifier = Modifier,
) {
    // Above the phase switch, so that the chip row keeps its place while the list reloads.
    val filterChips = rememberLazyListState()
    PullToRefreshBox(
        isRefreshing = state.isRefreshing,
        onRefresh = onRefresh,
        modifier = modifier,
        contentAlignment = Alignment.TopCenter,
    ) {
        SavedListBody(
            state = state,
            header = {
                Column {
                    Masthead(title = stringResource(R.string.saved_title))
                    if (state.showsFilterChips) {
                        SavedFilterChipsRow(
                            filter = state.filter,
                            onFilterSelected = onFilterSelected,
                            listState = filterChips,
                            modifier = Modifier.padding(vertical = TownCrierSpacing.sm),
                        )
                    }
                }
            },
            onRetry = onRetry,
            onApplicationClick = onApplicationClick,
            modifier = Modifier.contentWidth().fillMaxHeight(),
        )
    }
}

@Composable
private fun SavedListBody(
    state: SavedListUiState,
    header: @Composable () -> Unit,
    onRetry: () -> Unit,
    onApplicationClick: (PlanningApplication) -> Unit,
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
            SavedEmpty(state.emptyState, header, modifier)
        }

        ScreenPhase.Content -> {
            val headerAndError: @Composable () -> Unit = {
                Column {
                    header()
                    state.error?.let { ErrorNotice(error = it, onRetry = onRetry) }
                }
            }
            if (state.displayed.isEmpty()) {
                SavedEmpty(state.emptyState, headerAndError, modifier)
            } else {
                SavedRows(state, headerAndError, onApplicationClick, modifier)
            }
        }
    }
}

@Composable
private fun SavedRows(
    state: SavedListUiState,
    header: @Composable () -> Unit,
    onApplicationClick: (PlanningApplication) -> Unit,
    modifier: Modifier = Modifier,
) {
    LazyColumn(
        modifier = modifier,
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
        contentPadding = PaddingValues(bottom = TownCrierSpacing.sm),
    ) {
        item { header() }
        items(state.displayed, key = { it.applicationUid.value }) { saved ->
            val application = saved.application
            if (application != null) {
                ApplicationRow(
                    application = application,
                    onClick = { onApplicationClick(application) },
                    modifier = Modifier.padding(horizontal = TownCrierSpacing.md),
                )
            }
        }
    }
}

@Composable
private fun SavedEmpty(
    emptyState: SavedListEmptyState,
    header: @Composable () -> Unit,
    modifier: Modifier = Modifier,
) {
    val noMatches = emptyState == SavedListEmptyState.NoMatches
    EmptyState(
        icon = if (noMatches) Icons.Filled.FilterList else Icons.Filled.BookmarkBorder,
        title = stringResource(if (noMatches) R.string.saved_no_matches_title else R.string.saved_empty_title),
        message = stringResource(if (noMatches) R.string.saved_no_matches_message else R.string.saved_empty_message),
        modifier = modifier,
        header = header,
    )
}

private val SAVED_FILTERABLE_STATUSES =
    listOf(
        ApplicationStatus.Undecided,
        ApplicationStatus.Permitted,
        ApplicationStatus.Conditions,
        ApplicationStatus.Rejected,
        ApplicationStatus.Withdrawn,
        ApplicationStatus.Appealed,
    )

@Composable
private fun SavedFilterChipsRow(
    filter: ApplicationStatus?,
    onFilterSelected: (ApplicationStatus?) -> Unit,
    listState: LazyListState,
    modifier: Modifier = Modifier,
) {
    LazyRow(
        state = listState,
        modifier = modifier,
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
        contentPadding = PaddingValues(horizontal = TownCrierSpacing.md),
    ) {
        item {
            CapsuleChip(
                label = stringResource(R.string.applications_filter_all),
                selected = filter == null,
                onClick = { onFilterSelected(null) },
            )
        }
        items(SAVED_FILTERABLE_STATUSES) { status ->
            CapsuleChip(
                label = savedStatusLabel(status),
                selected = filter == status,
                onClick = { onFilterSelected(status) },
            )
        }
    }
}

@Composable
private fun savedStatusLabel(status: ApplicationStatus): String =
    when (status) {
        ApplicationStatus.Undecided -> stringResource(R.string.application_status_pending)
        ApplicationStatus.Permitted -> stringResource(R.string.application_status_permitted)
        ApplicationStatus.Conditions -> stringResource(R.string.application_status_conditions)
        ApplicationStatus.Rejected -> stringResource(R.string.application_status_rejected)
        ApplicationStatus.Withdrawn -> stringResource(R.string.application_status_withdrawn)
        ApplicationStatus.Appealed -> stringResource(R.string.application_status_appealed)
        else -> stringResource(R.string.application_status_unknown)
    }

@Preview(name = "empty, light")
@Preview(name = "empty, dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun SavedListScreenEmptyPreview() {
    TownCrierTheme {
        SavedListScreen(
            state = SavedListUiState(isLoading = false),
            onFilterSelected = {},
            onRefresh = {},
            onRetry = {},
            onApplicationClick = {},
            onSettingsClick = {},
        )
    }
}
