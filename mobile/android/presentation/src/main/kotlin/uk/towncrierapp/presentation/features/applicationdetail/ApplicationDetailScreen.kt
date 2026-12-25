package uk.towncrierapp.presentation.features.applicationdetail

import android.content.res.Configuration
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Bookmark
import androidx.compose.material.icons.filled.BookmarkBorder
import androidx.compose.material.icons.filled.Share
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.LocalAuthority
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.applications.StatusEvent
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.PrimaryButton
import uk.towncrierapp.presentation.designsystem.components.SectionHeader
import uk.towncrierapp.presentation.designsystem.components.StatusBadge
import uk.towncrierapp.presentation.designsystem.components.StatusTimeline
import uk.towncrierapp.presentation.designsystem.components.statusDisplay
import uk.towncrierapp.presentation.designsystem.contentWidth
import uk.towncrierapp.presentation.errors.errorMessageText
import uk.towncrierapp.presentation.features.OnScreenAppear
import uk.towncrierapp.presentation.links.rememberWebPageOpener
import java.time.LocalDate

@Composable
public fun ApplicationDetailRoute(
    viewModel: ApplicationDetailViewModel,
    onBack: () -> Unit,
    onShare: (String) -> Unit,
    modifier: Modifier = Modifier,
    footer: @Composable () -> Unit = {},
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val snackbarHost = remember { SnackbarHostState() }
    val openPage = rememberWebPageOpener(snackbarHost)

    OnScreenAppear {
        viewModel.refresh()
        viewModel.checkSavedState()
    }

    ApplicationDetailScreen(
        state = state,
        onBack = onBack,
        onSaveToggleClick = viewModel::toggleSave,
        onPortalClick = { url -> viewModel.openPortal(url, openPage) },
        onShareClick = { viewModel.makeShareLink()?.let(onShare) },
        modifier = modifier,
        snackbarHost = snackbarHost,
        footer = footer,
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun ApplicationDetailScreen(
    state: ApplicationDetailUiState,
    onBack: () -> Unit,
    onSaveToggleClick: () -> Unit,
    onPortalClick: (String) -> Unit,
    onShareClick: () -> Unit,
    modifier: Modifier = Modifier,
    snackbarHost: SnackbarHostState = remember { SnackbarHostState() },
    footer: @Composable () -> Unit = {},
) {
    Scaffold(
        modifier = modifier,
        snackbarHost = { SnackbarHost(snackbarHost) },
        topBar = {
            ApplicationDetailTopBar(
                isSaved = state.isSaved,
                canSave = state.canSave,
                canShare = state.canShare,
                onBack = onBack,
                onSaveToggleClick = onSaveToggleClick,
                onShareClick = onShareClick,
            )
        },
    ) { contentPadding ->
        ApplicationDetailContent(
            state = state,
            onPortalClick = onPortalClick,
            modifier = Modifier.padding(contentPadding).fillMaxSize().contentWidth(),
            footer = footer,
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun ApplicationDetailTopBar(
    isSaved: Boolean,
    canSave: Boolean,
    canShare: Boolean,
    onBack: () -> Unit,
    onSaveToggleClick: () -> Unit,
    onShareClick: () -> Unit,
) {
    TopAppBar(
        title = { Text(stringResource(R.string.application_detail_title)) },
        navigationIcon = {
            IconButton(onClick = onBack) {
                Icon(
                    imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                    contentDescription = stringResource(R.string.back_content_description),
                )
            }
        },
        actions = {
            if (canSave) {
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
            // Hidden, never disabled, until the by-id refresh supplies a slug.
            if (canShare) {
                IconButton(onClick = onShareClick) {
                    Icon(
                        imageVector = Icons.Filled.Share,
                        contentDescription = stringResource(R.string.application_detail_share_content_description),
                    )
                }
            }
        },
    )
}

@Composable
private fun ApplicationDetailContent(
    state: ApplicationDetailUiState,
    onPortalClick: (String) -> Unit,
    modifier: Modifier = Modifier,
    footer: @Composable () -> Unit = {},
) {
    val application = state.application
    Column(
        modifier = modifier.verticalScroll(rememberScrollState()).padding(TownCrierSpacing.md),
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.lg),
    ) {
        val display = statusDisplay(application.status)
        StatusBadge(label = display.label, color = display.color, icon = display.icon)
        Text(text = application.description, style = MaterialTheme.typography.titleLarge)
        FieldsCard(application)
        Column(verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
            SectionHeader(text = stringResource(R.string.application_detail_timeline_heading))
            StatusTimeline(items = state.timeline)
        }
        application.portalUrl?.let { url ->
            PrimaryButton(
                text = stringResource(R.string.application_detail_portal_button),
                onClick = { onPortalClick(url) },
            )
        }
        state.error?.let { error ->
            Text(
                text = errorMessageText(error),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.error,
            )
        }
        footer()
    }
}

// Previews cannot see :domain's testFixtures from the main source set.
private val previewApplication =
    PlanningApplication(
        id = PlanningApplicationId("42", "24/0001"),
        reference = "24/0001",
        authority = LocalAuthority(code = "42", name = "Camden", slug = "camden"),
        status = ApplicationStatus.Permitted,
        receivedDate = LocalDate.of(2026, 1, 15),
        description = "Two-storey rear extension with roof lantern",
        address = "1 Example Street, Camden, London",
        portalUrl = "https://planningpublicaccess.camden.gov.uk/example",
        statusHistory =
            listOf(
                StatusEvent(ApplicationStatus.Undecided, LocalDate.of(2026, 1, 15)),
                StatusEvent(ApplicationStatus.Permitted, LocalDate.of(2026, 3, 2)),
            ),
    )

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun ApplicationDetailScreenPreview() {
    TownCrierTheme {
        ApplicationDetailScreen(
            state =
                ApplicationDetailUiState(
                    application = previewApplication,
                    isSaved = true,
                    authoritySlug = "camden",
                ),
            onBack = {},
            onSaveToggleClick = {},
            onPortalClick = {},
            onShareClick = {},
        )
    }
}

@Preview(name = "before by-id refresh (no slug, no share)")
@Composable
private fun ApplicationDetailScreenBeforeRefreshPreview() {
    TownCrierTheme {
        ApplicationDetailScreen(
            state = ApplicationDetailUiState(application = previewApplication.copy(statusHistory = emptyList())),
            onBack = {},
            onSaveToggleClick = {},
            onPortalClick = {},
            onShareClick = {},
        )
    }
}
