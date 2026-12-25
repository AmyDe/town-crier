package uk.towncrierapp.presentation.features.conversion

import android.content.res.Configuration
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.ModalBottomSheet
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.rememberModalBottomSheetState
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.paneTitle
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.domain.anonymous.AnonymousArea
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.Postcode
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.ErrorBanner
import uk.towncrierapp.presentation.designsystem.components.PrimaryButton
import uk.towncrierapp.presentation.designsystem.noticeCard
import uk.towncrierapp.presentation.errors.errorMessageText
import uk.towncrierapp.presentation.features.watchzones.RadiusFormatter
import uk.towncrierapp.presentation.features.watchzones.ZonePreview

/** Offers the area saved before signing in as a watch zone. Nothing is shown unless the model asks for it. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
public fun AreaConversionSheet(viewModel: AreaConversionViewModel) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val area = state.area
    if (!state.isSheetShown || area == null) return
    val title = stringResource(R.string.conversion_title)
    ModalBottomSheet(
        modifier = Modifier.semantics { paneTitle = title },
        onDismissRequest = viewModel::closeSheet,
        sheetState = rememberModalBottomSheetState(skipPartiallyExpanded = true),
    ) {
        AreaConversionContent(state, area, onAddClick = viewModel::add, onNotNowClick = viewModel::closeSheet)
    }
}

@Composable
private fun AreaConversionContent(
    state: AreaConversionUiState,
    area: AnonymousArea,
    onAddClick: () -> Unit,
    onNotNowClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier =
            modifier
                .fillMaxWidth()
                .verticalScroll(rememberScrollState())
                .padding(horizontal = TownCrierSpacing.lg, vertical = TownCrierSpacing.sm),
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.md),
    ) {
        Text(
            text = stringResource(R.string.conversion_title),
            style = MaterialTheme.typography.titleLarge,
            color = MaterialTheme.colorScheme.onSurface,
            modifier = Modifier.semantics { heading() },
        )
        Text(
            text = stringResource(R.string.conversion_message),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        state.error?.let { error ->
            ErrorBanner(message = errorMessageText(error), failureCount = state.failureCount)
        }
        AreaRow(area)
        PrimaryButton(
            text =
                stringResource(
                    if (state.isSaving) R.string.conversion_adding_button else R.string.conversion_add_button,
                ),
            onClick = onAddClick,
            enabled = !state.isSaving,
        )
        TextButton(onClick = onNotNowClick, modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)) {
            Text(stringResource(R.string.conversion_not_now_button))
        }
    }
}

@Composable
private fun AreaRow(area: AnonymousArea) {
    Row(
        modifier = Modifier.fillMaxWidth().noticeCard().padding(TownCrierSpacing.md),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        ZonePreview(area.centre, area.radiusMetres, boundary = null, modifier = Modifier.size(56.dp))
        Column(modifier = Modifier.weight(1f)) {
            Text(
                text = RadiusFormatter.format(area.radiusMetres),
                style = TownCrierTheme.mono,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(text = area.name, style = MaterialTheme.typography.titleMedium)
        }
    }
}

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Preview(name = "200% font", fontScale = 2f, widthDp = 360, heightDp = 640)
@Composable
private fun AreaConversionContentPreview() {
    val area = AnonymousArea("1", "Home", Postcode.parse("CB1 2AD")!!, Coordinate(52.2, 0.12), 1_500.0)
    TownCrierTheme {
        Surface {
            AreaConversionContent(AreaConversionUiState(area = area), area, onAddClick = {}, onNotNowClick = {})
        }
    }
}
