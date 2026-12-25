package uk.towncrierapp.presentation.features.anonymous

import android.content.res.Configuration
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.domain.anonymous.AnonymousArea
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.ChromeTextScale
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.ErrorBanner
import uk.towncrierapp.presentation.designsystem.components.FormColumn
import uk.towncrierapp.presentation.designsystem.components.SectionHeader
import uk.towncrierapp.presentation.errors.errorMessageText
import uk.towncrierapp.presentation.features.watchzones.NameSection
import uk.towncrierapp.presentation.features.watchzones.PostcodeSection
import uk.towncrierapp.presentation.features.watchzones.RadiusSlider
import uk.towncrierapp.presentation.features.watchzones.ZonePreview

private val RADIUS_RANGE = AnonymousArea.MIN_RADIUS_METRES.toFloat()..AnonymousArea.MAX_RADIUS_METRES.toFloat()

/** [onClose] leaves the editor: on Cancel, and once a save is made. */
@Composable
public fun AnonymousZoneEditorRoute(
    viewModel: AnonymousZoneEditorViewModel,
    onClose: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    LaunchedEffect(state.isSaved) {
        if (state.isSaved) onClose()
    }
    AnonymousZoneEditorScreen(
        state = state,
        onNameChange = viewModel::onNameChange,
        onPostcodeChange = viewModel::onPostcodeChange,
        onLookUpClick = viewModel::lookUp,
        onRadiusChange = viewModel::onRadiusChange,
        onSaveClick = viewModel::save,
        onCancelClick = onClose,
        modifier = modifier,
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun AnonymousZoneEditorScreen(
    state: AnonymousZoneEditorUiState,
    onNameChange: (String) -> Unit,
    onPostcodeChange: (String) -> Unit,
    onLookUpClick: () -> Unit,
    onRadiusChange: (Float) -> Unit,
    onSaveClick: () -> Unit,
    onCancelClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Scaffold(
        modifier = modifier,
        topBar = {
            ChromeTextScale {
                TopAppBar(
                    title = { Text(stringResource(R.string.anonymous_editor_title)) },
                    navigationIcon = {
                        TextButton(onClick = onCancelClick) {
                            Text(stringResource(R.string.watch_zone_editor_cancel_button))
                        }
                    },
                    actions = {
                        TextButton(onClick = onSaveClick, enabled = state.canSave) {
                            Text(stringResource(R.string.watch_zone_editor_save_button))
                        }
                    },
                )
            }
        },
    ) { contentPadding ->
        Column(modifier = Modifier.padding(contentPadding).consumeWindowInsets(contentPadding).fillMaxSize()) {
            state.error?.let { error ->
                ErrorBanner(
                    message = errorMessageText(error),
                    failureCount = state.failureCount,
                    modifier = Modifier.padding(horizontal = TownCrierSpacing.md, vertical = TownCrierSpacing.sm),
                )
            }
            EditorForm(
                state = state,
                onNameChange = onNameChange,
                onPostcodeChange = onPostcodeChange,
                onLookUpClick = onLookUpClick,
                onRadiusChange = onRadiusChange,
                modifier = Modifier.weight(1f),
            )
        }
    }
}

@Composable
private fun EditorForm(
    state: AnonymousZoneEditorUiState,
    onNameChange: (String) -> Unit,
    onPostcodeChange: (String) -> Unit,
    onLookUpClick: () -> Unit,
    onRadiusChange: (Float) -> Unit,
    modifier: Modifier = Modifier,
) {
    val centre = state.centre ?: return
    FormColumn(
        modifier = modifier.fillMaxSize(),
        contentPadding = PaddingValues(TownCrierSpacing.md),
        spacing = TownCrierSpacing.lg,
    ) {
        NameSection(
            name = state.name,
            onNameChange = onNameChange,
            label = stringResource(R.string.anonymous_editor_name_label),
            placeholder = stringResource(R.string.anonymous_editor_name_placeholder),
            footer = stringResource(R.string.anonymous_editor_name_footer),
        )
        PostcodeSection(
            postcode = state.postcodeInput,
            isLoading = state.isLookingUp,
            onPostcodeChange = onPostcodeChange,
            onLookUpClick = onLookUpClick,
            footer = stringResource(R.string.anonymous_editor_postcode_footer),
        )
        Column(verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
            SectionHeader(stringResource(R.string.watch_zone_editor_radius_label))
            RadiusSlider(state.radiusMetres, RADIUS_RANGE, onRadiusChange)
        }
        Column(verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
            SectionHeader(stringResource(R.string.watch_zone_editor_preview_label))
            ZonePreview(
                centre = centre,
                radiusMetres = state.radiusMetres.toDouble(),
                boundary = null,
                modifier = Modifier.fillMaxWidth().height(220.dp),
            )
        }
    }
}

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Preview(name = "200% font", fontScale = 2f, widthDp = 360, heightDp = 640)
@Composable
private fun AnonymousZoneEditorScreenPreview() {
    TownCrierTheme {
        AnonymousZoneEditorScreen(
            state = AnonymousZoneEditorUiState(name = "Home", radiusMetres = 1_500f, centre = Coordinate(52.2, 0.12)),
            onNameChange = {},
            onPostcodeChange = {},
            onLookUpClick = {},
            onRadiusChange = {},
            onSaveClick = {},
            onCancelClick = {},
        )
    }
}
