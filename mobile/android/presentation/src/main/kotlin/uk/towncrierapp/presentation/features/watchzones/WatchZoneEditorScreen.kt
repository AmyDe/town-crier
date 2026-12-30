package uk.towncrierapp.presentation.features.watchzones

import android.content.res.Configuration
import androidx.activity.compose.BackHandler
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.material3.TopAppBarDefaults
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.saveable.rememberSaveableStateHolder
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.tooling.preview.Preview
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.ChromeTextScale
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.ErrorBanner
import uk.towncrierapp.presentation.designsystem.components.FormColumn
import uk.towncrierapp.presentation.designsystem.components.LargeZoneWarning
import uk.towncrierapp.presentation.errors.errorMessageText
import uk.towncrierapp.presentation.features.LeaveGuard

/**
 * The watch zone editor. [onSaveSuccess] fires only after a save, and [onDismiss] on Cancel or back.
 * [onViewPlans] opens the plans. When it is null, every upsell only informs.
 */
@Composable
public fun WatchZoneEditorRoute(
    viewModel: WatchZoneEditorViewModel,
    leaveGuard: LeaveGuard,
    onSaveSuccess: () -> Unit,
    onDismiss: () -> Unit,
    modifier: Modifier = Modifier,
    onViewPlans: (() -> Unit)? = null,
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()

    LaunchedEffect(state.saveCompleted) {
        if (state.saveCompleted) {
            viewModel.consumeSaveCompleted()
            onSaveSuccess()
        }
    }
    val viewPlansFromSheet =
        onViewPlans?.let { open ->
            {
                viewModel.dismissUpsell()
                open()
            }
        }
    state.upsell?.let { upsell -> EditorUpsellSheet(upsell, viewModel::dismissUpsell, viewPlansFromSheet) }

    var isAskingToDiscard by rememberSaveable { mutableStateOf(false) }
    BackHandler(enabled = state.hasUnsavedChanges) { isAskingToDiscard = true }
    DisposableEffect(leaveGuard, state.hasUnsavedChanges) {
        val release = if (state.hasUnsavedChanges) leaveGuard.hold { isAskingToDiscard = true } else null
        onDispose { release?.invoke() }
    }
    if (isAskingToDiscard) {
        DiscardChangesDialog(
            onDiscard = {
                isAskingToDiscard = false
                onDismiss()
            },
            onKeepEditing = { isAskingToDiscard = false },
        )
    }

    val catalog = state.workFilter.catalog
    // The editor keeps its scroll position while the picker is on top of it.
    val editorState = rememberSaveableStateHolder()
    if (state.workFilter.isPickerShown && catalog != null) {
        BackHandler { viewModel.onWorkFilterEvent(WorkFilterEvent.PickerClosed) }
        WorkTagPickerScreen(
            catalog = catalog,
            selection = state.workFilter.selection,
            onEvent = viewModel::onWorkFilterEvent,
            modifier = modifier,
        )
        return
    }

    editorState.SaveableStateProvider(EDITOR_STATE_KEY) {
        WatchZoneEditorScreen(
            state = state,
            onWorkFilterClick = { viewModel.onWorkFilterEvent(WorkFilterEvent.RowClicked) },
            onNameChange = viewModel::updateName,
            onPostcodeChange = viewModel::updatePostcode,
            onLookUpClick = viewModel::submitPostcode,
            onRadiusChange = viewModel::updateRadius,
            onPushEnabledChange = viewModel::updatePushEnabled,
            onEmailInstantEnabledChange = viewModel::updateEmailInstantEnabled,
            onViewPlans = onViewPlans,
            onLockedAlertClick = viewModel::requestInstantAlertUpgrade,
            onShapeEvent = viewModel::onShapeEvent,
            onSaveClick = viewModel::save,
            onCancelClick = { if (state.hasUnsavedChanges) isAskingToDiscard = true else onDismiss() },
            modifier = modifier,
        )
    }
}

private const val EDITOR_STATE_KEY = "editor"

@Composable
private fun EditorUpsellSheet(
    upsell: EditorUpsell,
    onDismiss: () -> Unit,
    onViewPlans: (() -> Unit)?,
) {
    when (upsell) {
        EditorUpsell.INSTANT_ALERTS -> {
            UpsellSheet(
                title = stringResource(R.string.watch_zone_alerts_gate_title),
                feature = stringResource(R.string.watch_zone_alerts_gate_feature),
                body = stringResource(R.string.watch_zone_alerts_gate_body),
                onDismiss = onDismiss,
                onViewPlans = onViewPlans,
            )
        }

        EditorUpsell.CUSTOM_SHAPE -> {
            UpsellSheet(
                title = stringResource(R.string.watch_zone_editor_custom_shape_header),
                body = stringResource(R.string.watch_zone_editor_custom_shape_upsell),
                onDismiss = onDismiss,
                onViewPlans = onViewPlans,
            )
        }

        EditorUpsell.ZONE_QUOTA -> {
            UpsellSheet(
                title = stringResource(R.string.watch_zone_quota_title),
                body = stringResource(R.string.watch_zone_quota_body),
                onDismiss = onDismiss,
                onViewPlans = onViewPlans,
            )
        }
    }
}

@Composable
private fun DiscardChangesDialog(
    onDiscard: () -> Unit,
    onKeepEditing: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onKeepEditing,
        title = { Text(stringResource(R.string.watch_zone_editor_discard_title)) },
        text = { Text(stringResource(R.string.watch_zone_editor_discard_message)) },
        confirmButton = {
            TextButton(onClick = onDiscard) { Text(stringResource(R.string.watch_zone_editor_discard_button)) }
        },
        dismissButton = {
            TextButton(onClick = onKeepEditing) { Text(stringResource(R.string.watch_zone_editor_keep_editing_button)) }
        },
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun WatchZoneEditorScreen(
    state: WatchZoneEditorUiState,
    onNameChange: (String) -> Unit,
    onPostcodeChange: (String) -> Unit,
    onLookUpClick: () -> Unit,
    onRadiusChange: (Float) -> Unit,
    onPushEnabledChange: (Boolean) -> Unit,
    onEmailInstantEnabledChange: (Boolean) -> Unit,
    onLockedAlertClick: () -> Unit,
    onShapeEvent: (WatchZoneShapeEvent) -> Unit,
    onSaveClick: () -> Unit,
    onCancelClick: () -> Unit,
    onWorkFilterClick: () -> Unit,
    modifier: Modifier = Modifier,
    onViewPlans: (() -> Unit)? = null,
) {
    Scaffold(
        modifier = modifier,
        topBar = { EditorTopBar(state = state, onSaveClick = onSaveClick, onCancelClick = onCancelClick) },
    ) { contentPadding ->
        Column(modifier = Modifier.padding(contentPadding).consumeWindowInsets(contentPadding).fillMaxSize()) {
            state.bannerError?.let { error ->
                ErrorBanner(
                    message = errorMessageText(error),
                    failureCount = state.failureCount,
                    modifier = Modifier.padding(horizontal = TownCrierSpacing.md, vertical = TownCrierSpacing.sm),
                )
            }
            FormColumn(
                modifier = Modifier.weight(1f).fillMaxWidth(),
                contentPadding = PaddingValues(TownCrierSpacing.md),
                spacing = TownCrierSpacing.lg,
            ) {
                NameSection(name = state.name, onNameChange = onNameChange)

                if (!state.isEditing) {
                    PostcodeSection(
                        postcode = state.postcode,
                        isLoading = state.isLoading,
                        onPostcodeChange = onPostcodeChange,
                        onLookUpClick = onLookUpClick,
                    )
                }

                if (state.geocodedCoordinate != null) {
                    ShapeSection(
                        state = state,
                        onRadiusChange = onRadiusChange,
                        onShapeEvent = onShapeEvent,
                        onViewPlans = onViewPlans,
                    )
                }

                WorkFilterSection(filter = state.workFilter, onOpen = onWorkFilterClick, onViewPlans = onViewPlans)

                NotificationsSection(
                    state = state,
                    onPushEnabledChange = onPushEnabledChange,
                    onEmailInstantEnabledChange = onEmailInstantEnabledChange,
                    onUpgradeRequired = onLockedAlertClick,
                )
            }
        }
    }
}

@Composable
private fun ShapeSection(
    state: WatchZoneEditorUiState,
    onRadiusChange: (Float) -> Unit,
    onShapeEvent: (WatchZoneShapeEvent) -> Unit,
    onViewPlans: (() -> Unit)?,
    modifier: Modifier = Modifier,
) {
    val coordinate = requireNotNull(state.geocodedCoordinate) { "ShapeSection requires a geocoded coordinate" }
    val lockedBoundary = state.storedBoundary.takeIf { state.isShapeLocked }
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.lg)) {
        if (state.allowsCustomBoundary) {
            ShapeModeSection(
                shapeMode = state.shapeMode,
                onShapeModeChange = { mode -> onShapeEvent(WatchZoneShapeEvent.ModeSelected(mode)) },
            )
        }

        when {
            lockedBoundary != null -> {
                LockedShapeSection(coordinate, state.radiusMetres.toDouble(), lockedBoundary)
            }

            state.shapeMode == WatchZoneShapeMode.CUSTOM -> {
                PolygonDrawingSection(
                    vertices = state.polygonVertices,
                    centre = coordinate,
                    onShapeEvent = onShapeEvent,
                )
            }

            else -> {
                RadiusSection(state = state, onRadiusChange = onRadiusChange, onViewPlans = onViewPlans)
                PreviewSection(coordinate, state.radiusMetres.toDouble())
            }
        }

        if (state.showsLargeZoneWarning) {
            LargeZoneWarning()
        }

        if (!state.allowsCustomBoundary && lockedBoundary == null) {
            CustomShapeUpsellSection(onViewPlans = onViewPlans)
        }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun EditorTopBar(
    state: WatchZoneEditorUiState,
    onSaveClick: () -> Unit,
    onCancelClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val titleRes = if (state.isEditing) R.string.watch_zone_editor_title_edit else R.string.watch_zone_editor_title_new
    // The title shares one line with two text buttons.
    ChromeTextScale {
        TopAppBar(
            modifier = modifier,
            title = { Text(text = stringResource(titleRes), maxLines = 1, overflow = TextOverflow.Ellipsis) },
            navigationIcon = {
                TextButton(onClick = onCancelClick) { Text(stringResource(R.string.watch_zone_editor_cancel_button)) }
            },
            actions = {
                TextButton(
                    onClick = onSaveClick,
                    enabled = state.isSaveEnabled && !state.isLoading && !state.isSaving,
                ) {
                    Text(stringResource(R.string.watch_zone_editor_save_button))
                }
            },
            colors = TopAppBarDefaults.topAppBarColors(),
        )
    }
}

@Preview(name = "new zone, light")
@Preview(name = "new zone, dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun WatchZoneEditorScreenNewPreview() {
    TownCrierTheme {
        WatchZoneEditorScreen(
            state = WatchZoneEditorUiState(name = "Home"),
            onNameChange = {},
            onPostcodeChange = {},
            onLookUpClick = {},
            onRadiusChange = {},
            onPushEnabledChange = {},
            onEmailInstantEnabledChange = {},
            onLockedAlertClick = {},
            onShapeEvent = {},
            onSaveClick = {},
            onWorkFilterClick = {},
            onCancelClick = {},
        )
    }
}

@Preview(name = "geocoded, free tier: radius + custom-shape upsell")
@Composable
private fun WatchZoneEditorScreenGeocodedPreview() {
    TownCrierTheme {
        WatchZoneEditorScreen(
            state =
                WatchZoneEditorUiState(
                    name = "Home",
                    geocodedCoordinate = Coordinate(51.5074, -0.1278),
                    radiusMetres = 2_500f,
                    maxRadiusMetres = 5_000f,
                    canUnlockLargerRadius = true,
                    isSaveEnabled = true,
                ),
            onNameChange = {},
            onPostcodeChange = {},
            onLookUpClick = {},
            onRadiusChange = {},
            onPushEnabledChange = {},
            onEmailInstantEnabledChange = {},
            onLockedAlertClick = {},
            onShapeEvent = {},
            onSaveClick = {},
            onWorkFilterClick = {},
            onCancelClick = {},
        )
    }
}

@Preview(name = "geocoded, paid tier: shape toggle")
@Preview(name = "geocoded, paid tier: shape toggle, dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun WatchZoneEditorScreenShapeTogglePreview() {
    TownCrierTheme {
        WatchZoneEditorScreen(
            state =
                WatchZoneEditorUiState(
                    name = "Home",
                    geocodedCoordinate = Coordinate(51.5074, -0.1278),
                    radiusMetres = 2_500f,
                    maxRadiusMetres = 10_000f,
                    allowsCustomBoundary = true,
                    isSaveEnabled = true,
                ),
            onNameChange = {},
            onPostcodeChange = {},
            onLookUpClick = {},
            onRadiusChange = {},
            onPushEnabledChange = {},
            onEmailInstantEnabledChange = {},
            onLockedAlertClick = {},
            onShapeEvent = {},
            onSaveClick = {},
            onWorkFilterClick = {},
            onCancelClick = {},
        )
    }
}
