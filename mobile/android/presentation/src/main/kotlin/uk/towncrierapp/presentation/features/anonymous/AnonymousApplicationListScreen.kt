package uk.towncrierapp.presentation.features.anonymous

import android.content.res.Configuration
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.statusBarsPadding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.FindInPage
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.pulltorefresh.PullToRefreshBox
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.LocalAuthority
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.auth.AuthScreen
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.ApplicationRow
import uk.towncrierapp.presentation.designsystem.components.CapsuleChip
import uk.towncrierapp.presentation.designsystem.components.EmptyState
import uk.towncrierapp.presentation.designsystem.components.ErrorState
import uk.towncrierapp.presentation.designsystem.components.ListSkeleton
import uk.towncrierapp.presentation.designsystem.components.Masthead
import uk.towncrierapp.presentation.designsystem.contentWidth
import uk.towncrierapp.presentation.features.ScreenPhase
import uk.towncrierapp.presentation.features.login.LoginUiState
import java.time.LocalDate

@Composable
public fun AnonymousApplicationListRoute(
    viewModel: AnonymousApplicationListViewModel,
    login: LoginUiState,
    onSignInRequested: (AuthScreen) -> Unit,
    onApplicationSelected: (PlanningApplication) -> Unit,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    var isSignUpSheetShown by rememberSaveable { mutableStateOf(false) }
    WithAccountBanner(
        login = login,
        onCreateAccountClick = { onSignInRequested(AuthScreen.SignUp) },
        onSignInClick = { onSignInRequested(AuthScreen.LogIn) },
        modifier = modifier,
    ) { placement ->
        AnonymousApplicationListScreen(
            state = state,
            // Beside the banner the screen is short, and the header must leave room for a row.
            isHeaderCompact = placement == BannerPlacement.BESIDE,
            onRefresh = viewModel::refresh,
            onRetry = viewModel::load,
            onApplicationClick = onApplicationSelected,
            onAddAreaClick = { isSignUpSheetShown = true },
        )
    }
    if (isSignUpSheetShown) {
        SignUpSheet(login, onSignInRequested, onDismiss = { isSignUpSheetShown = false })
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun AnonymousApplicationListScreen(
    state: AnonymousApplicationListUiState,
    onRefresh: () -> Unit,
    onRetry: () -> Unit,
    onApplicationClick: (PlanningApplication) -> Unit,
    modifier: Modifier = Modifier,
    isHeaderCompact: Boolean = false,
    onAddAreaClick: () -> Unit = {},
) {
    Surface(modifier = modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        PullToRefreshBox(
            isRefreshing = state.isRefreshing,
            onRefresh = onRefresh,
            modifier = Modifier.statusBarsPadding().fillMaxSize(),
            contentAlignment = Alignment.TopCenter,
        ) {
            val body = Modifier.contentWidth().fillMaxHeight()
            val header: @Composable () -> Unit = { ListHeader(state.areaName, isHeaderCompact, onAddAreaClick) }
            when (val phase = state.phase) {
                ScreenPhase.Loading -> {
                    ListSkeleton(modifier = body, header = header)
                }

                is ScreenPhase.Failed -> {
                    ErrorState(error = phase.error, onRetry = onRetry, modifier = body, header = header)
                }

                ScreenPhase.Empty -> {
                    EmptyState(
                        icon = Icons.Filled.FindInPage,
                        title = stringResource(R.string.anonymous_empty_title),
                        message = stringResource(R.string.anonymous_empty_message),
                        modifier = body,
                        header = header,
                    )
                }

                ScreenPhase.Content -> {
                    LazyColumn(
                        modifier = body,
                        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
                        contentPadding = PaddingValues(bottom = TownCrierSpacing.sm),
                    ) {
                        item { header() }
                        items(state.applications, key = { it.id.value }) { application ->
                            ApplicationRow(
                                application = application,
                                onClick = { onApplicationClick(application) },
                                modifier = Modifier.padding(horizontal = TownCrierSpacing.md),
                            )
                        }
                    }
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ListHeader(
    areaName: String?,
    isCompact: Boolean,
    onAddAreaClick: () -> Unit,
) {
    val title = stringResource(R.string.applications_title)
    if (isCompact) {
        // The chips follow the title on its line, and wrap under it where they do not fit.
        FlowRow(verticalArrangement = Arrangement.Center) {
            Masthead(title = title, modifier = Modifier.width(IntrinsicSize.Max))
            if (areaName != null) AreaChips(areaName, onAddAreaClick)
        }
    } else {
        Column {
            Masthead(title = title)
            if (areaName != null) AreaChips(areaName, onAddAreaClick)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun AreaChips(
    areaName: String,
    onAddAreaClick: () -> Unit,
) {
    FlowRow(
        modifier = Modifier.padding(horizontal = TownCrierSpacing.md, vertical = TownCrierSpacing.sm),
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        CapsuleChip(label = areaName, selected = true, onClick = {})
        CapsuleChip(
            label = stringResource(R.string.anonymous_add_area_chip),
            spokenLabel = stringResource(R.string.anonymous_add_area_description),
            selected = false,
            onClick = onAddAreaClick,
        )
    }
}

// Previews cannot see :domain's testFixtures from the main source set.
private val previewApplication =
    PlanningApplication(
        id = PlanningApplicationId("42", "24/0001"),
        reference = "24/0001",
        authority = LocalAuthority(code = "42", name = "Camden"),
        status = ApplicationStatus.Undecided,
        receivedDate = LocalDate.of(2026, 1, 15),
        description = "Two-storey rear extension with roof lantern",
        address = "1 Example Street, Camden, London",
    )

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun AnonymousApplicationListScreenPreview() {
    TownCrierTheme {
        AnonymousApplicationListScreen(
            state =
                AnonymousApplicationListUiState(
                    areaName = "CB1 2AD",
                    applications = listOf(previewApplication),
                    isLoading = false,
                ),
            onRefresh = {},
            onRetry = {},
            onApplicationClick = {},
        )
    }
}

// An 800 x 360 dp phone in landscape, less its status and bottom bars.
@Preview(name = "landscape", widthDp = 800, heightDp = 232)
@Preview(name = "landscape, 200% font", fontScale = 2f, widthDp = 800, heightDp = 232)
@Composable
private fun AnonymousApplicationListLandscapePreview() {
    TownCrierTheme {
        WithAccountBanner(login = LoginUiState(), onCreateAccountClick = {}, onSignInClick = {}) {
            AnonymousApplicationListScreen(
                state =
                    AnonymousApplicationListUiState(
                        areaName = "CB1 2AD",
                        applications = listOf(previewApplication),
                        isLoading = false,
                    ),
                onRefresh = {},
                onRetry = {},
                onApplicationClick = {},
                isHeaderCompact = true,
            )
        }
    }
}
