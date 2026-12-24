package uk.towncrierapp.presentation.features.saved

import android.content.res.Configuration
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyRow
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Bookmark
import androidx.compose.material.icons.filled.Settings
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.ApplicationRow
import uk.towncrierapp.presentation.designsystem.components.CapsuleChip
import uk.towncrierapp.presentation.designsystem.components.ErrorNotice
import uk.towncrierapp.presentation.designsystem.components.ErrorState
import uk.towncrierapp.presentation.designsystem.components.Masthead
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
                title = { Text(stringResource(R.string.saved_title)) },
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
    Column(modifier = modifier) {
        Masthead(title = stringResource(R.string.saved_title))
        SavedFilterChipsRow(
            filter = state.filter,
            onFilterSelected = onFilterSelected,
            modifier = Modifier.padding(vertical = TownCrierSpacing.sm),
        )
        PullToRefreshBox(
            isRefreshing = state.isRefreshing,
            onRefresh = onRefresh,
            modifier = Modifier.weight(1f).fillMaxWidth(),
        ) {
            SavedListBody(state = state, onRetry = onRetry, onApplicationClick = onApplicationClick)
        }
    }
}

@Composable
private fun SavedListBody(
    state: SavedListUiState,
    onRetry: () -> Unit,
    onApplicationClick: (PlanningApplication) -> Unit,
) {
    when (val phase = state.phase) {
        ScreenPhase.Loading -> {
            Box(modifier = Modifier.fillMaxSize(), contentAlignment = Alignment.Center) { CircularProgressIndicator() }
        }

        is ScreenPhase.Failed -> {
            ErrorState(error = phase.error, onRetry = onRetry, modifier = Modifier.fillMaxSize())
        }

        ScreenPhase.Empty -> {
            SavedEmptyBox()
        }

        ScreenPhase.Content -> {
            Column(modifier = Modifier.fillMaxSize()) {
                state.error?.let { ErrorNotice(error = it, onRetry = onRetry) }
                val displayed = state.displayed
                if (displayed.isEmpty()) {
                    SavedEmptyBox()
                } else {
                    LazyColumn(
                        modifier = Modifier.fillMaxSize(),
                        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
                        contentPadding =
                            PaddingValues(horizontal = TownCrierSpacing.md, vertical = TownCrierSpacing.sm),
                    ) {
                        items(displayed, key = { it.applicationUid.value }) { saved ->
                            val application = saved.application
                            if (application != null) {
                                ApplicationRow(application = application, onClick = { onApplicationClick(application) })
                            }
                        }
                    }
                }
            }
        }
    }
}

// Scrollable so that pull to refresh still works with nothing in the list.
@Composable
private fun SavedEmptyBox() {
    Box(
        modifier = Modifier.fillMaxSize().verticalScroll(rememberScrollState()),
        contentAlignment = Alignment.Center,
    ) {
        SavedEmptyState()
    }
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
    modifier: Modifier = Modifier,
) {
    LazyRow(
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

@Composable
private fun SavedEmptyState(modifier: Modifier = Modifier) {
    Column(
        modifier = modifier.padding(TownCrierSpacing.xl),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.md),
    ) {
        Icon(
            imageVector = Icons.Filled.Bookmark,
            contentDescription = null,
            tint = TownCrierTheme.colors.textTertiary,
            modifier = Modifier.size(48.dp),
        )
        Text(text = stringResource(R.string.saved_empty_title), style = MaterialTheme.typography.titleMedium)
        Text(
            text = stringResource(R.string.saved_empty_message),
            style = MaterialTheme.typography.bodyLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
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
