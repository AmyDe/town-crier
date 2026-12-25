package uk.towncrierapp.presentation.features.anonymous

import android.content.res.Configuration
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Slider
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.font.FontFamily
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.FormColumn
import uk.towncrierapp.presentation.designsystem.components.PrimaryButton
import uk.towncrierapp.presentation.errors.errorMessageText
import uk.towncrierapp.presentation.features.watchzones.RadiusFormatter
import uk.towncrierapp.presentation.features.watchzones.ZonePreview

private const val MIN_RADIUS_METRES = 100f
private const val MAX_RADIUS_METRES = 2_000f
private const val RADIUS_STEPS = 18

@Composable
public fun AnonymousPostcodeRoute(
    viewModel: AnonymousPostcodeViewModel,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    AnonymousPostcodeScreen(
        state = state,
        onPostcodeChange = viewModel::onPostcodeChange,
        onRadiusChange = viewModel::onRadiusChange,
        onContinueClick = viewModel::submit,
        onBack = onBack,
        modifier = modifier,
    )
}

@Composable
internal fun AnonymousPostcodeScreen(
    state: AnonymousPostcodeUiState,
    onPostcodeChange: (String) -> Unit,
    onRadiusChange: (Float) -> Unit,
    onContinueClick: () -> Unit,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Surface(modifier = modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        FormColumn(modifier = Modifier.fillMaxSize().safeDrawingPadding()) {
            Text(
                text = stringResource(R.string.anonymous_postcode_title),
                style = MaterialTheme.typography.headlineMedium,
                modifier = Modifier.semantics { heading() },
            )
            Text(
                text = stringResource(R.string.anonymous_postcode_helper),
                style = MaterialTheme.typography.bodyLarge,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            PostcodeField(state, onPostcodeChange, onContinueClick)
            RadiusControl(state.radiusMetres, onRadiusChange)
            state.preview?.let { centre ->
                ZonePreview(
                    centre = centre,
                    radiusMetres = state.radiusMetres.toDouble(),
                    boundary = null,
                    modifier = Modifier.fillMaxWidth().height(200.dp),
                )
            }
            state.error?.let { error ->
                Text(
                    text = errorMessageText(error),
                    style = MaterialTheme.typography.bodyMedium,
                    color = MaterialTheme.colorScheme.error,
                    modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
                )
            }
            if (state.isSubmitting) {
                CircularProgressIndicator(modifier = Modifier.align(Alignment.CenterHorizontally))
            } else {
                PrimaryButton(
                    text = stringResource(R.string.anonymous_continue_button),
                    onClick = onContinueClick,
                    enabled = state.canSubmit,
                )
            }
            TextButton(onClick = onBack, modifier = Modifier.fillMaxWidth().heightIn(min = 48.dp)) {
                Text(stringResource(R.string.anonymous_back_button))
            }
        }
    }
}

@Composable
private fun PostcodeField(
    state: AnonymousPostcodeUiState,
    onPostcodeChange: (String) -> Unit,
    onContinueClick: () -> Unit,
) {
    val label = stringResource(R.string.anonymous_postcode_field_description)
    OutlinedTextField(
        value = state.postcode,
        onValueChange = onPostcodeChange,
        readOnly = state.isSubmitting,
        placeholder = { Text(stringResource(R.string.anonymous_postcode_placeholder)) },
        singleLine = true,
        textStyle = MaterialTheme.typography.bodyLarge.copy(fontFamily = FontFamily.Monospace),
        keyboardOptions =
            KeyboardOptions(
                capitalization = KeyboardCapitalization.Characters,
                autoCorrectEnabled = false,
                imeAction = ImeAction.Go,
            ),
        keyboardActions = KeyboardActions(onGo = { onContinueClick() }),
        modifier = Modifier.fillMaxWidth().semantics { contentDescription = label },
    )
}

@Composable
private fun RadiusControl(
    radiusMetres: Float,
    onRadiusChange: (Float) -> Unit,
) {
    val label = stringResource(R.string.anonymous_radius_content_description)
    val spoken = RadiusFormatter.spoken(radiusMetres.toDouble())
    Text(text = RadiusFormatter.format(radiusMetres.toDouble()), style = TownCrierTheme.bodyEmphasis)
    Slider(
        value = radiusMetres,
        onValueChange = onRadiusChange,
        valueRange = MIN_RADIUS_METRES..MAX_RADIUS_METRES,
        steps = RADIUS_STEPS,
        modifier =
            Modifier.semantics {
                contentDescription = label
                stateDescription = spoken
            },
    )
    Row(modifier = Modifier.fillMaxWidth()) {
        RadiusLimit(MIN_RADIUS_METRES)
        Spacer(modifier = Modifier.weight(1f).padding(horizontal = TownCrierSpacing.sm))
        RadiusLimit(MAX_RADIUS_METRES)
    }
}

@Composable
private fun RadiusLimit(metres: Float) {
    Text(
        text = RadiusFormatter.format(metres.toDouble()),
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

@Preview(name = "empty")
@Preview(name = "error, dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Preview(name = "200% font", fontScale = 2f, widthDp = 360, heightDp = 640)
@Composable
private fun AnonymousPostcodeScreenPreview() {
    TownCrierTheme {
        AnonymousPostcodeScreen(
            state = AnonymousPostcodeUiState(postcode = "nope", error = DomainError.InvalidPostcode("nope")),
            onPostcodeChange = {},
            onRadiusChange = {},
            onContinueClick = {},
            onBack = {},
        )
    }
}
