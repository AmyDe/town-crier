package uk.towncrierapp.presentation.features.onboarding

import android.content.res.Configuration
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.tooling.preview.Preview
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.FormColumn
import uk.towncrierapp.presentation.designsystem.components.PrimaryButton
import uk.towncrierapp.presentation.errors.errorMessageText

/** One action finds the postcode and moves on; a failure stays on the step, where the same button retries. */
@Composable
internal fun PostcodeEntryStep(
    state: OnboardingUiState,
    onPostcodeChange: (String) -> Unit,
    onSubmit: () -> Unit,
    modifier: Modifier = Modifier,
) {
    FormColumn(modifier = modifier) {
        Text(
            text = stringResource(R.string.onboarding_postcode_title),
            style = MaterialTheme.typography.headlineMedium,
            color = MaterialTheme.colorScheme.onBackground,
        )
        Text(
            text = stringResource(R.string.onboarding_postcode_subtitle),
            style = MaterialTheme.typography.bodyLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        val fieldLabel = stringResource(R.string.onboarding_postcode_field_description)
        OutlinedTextField(
            value = state.postcodeInput,
            onValueChange = onPostcodeChange,
            readOnly = state.isLookingUpPostcode,
            placeholder = { Text(stringResource(R.string.onboarding_postcode_placeholder)) },
            singleLine = true,
            keyboardOptions =
                KeyboardOptions(
                    capitalization = KeyboardCapitalization.Characters,
                    autoCorrectEnabled = false,
                    imeAction = ImeAction.Go,
                ),
            keyboardActions = KeyboardActions(onGo = { onSubmit() }),
            modifier = Modifier.fillMaxWidth().semantics { contentDescription = fieldLabel },
        )
        state.postcodeError?.let { error ->
            Text(
                text = errorMessageText(error),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.error,
                modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite },
            )
        }
        if (state.isLookingUpPostcode) {
            CircularProgressIndicator(
                modifier = Modifier.padding(TownCrierSpacing.sm),
                color = MaterialTheme.colorScheme.primary,
            )
        } else {
            PrimaryButton(
                text = stringResource(R.string.onboarding_continue_button),
                onClick = onSubmit,
                enabled = state.postcodeInput.isNotBlank(),
            )
        }
    }
}

@Preview(name = "empty")
@Composable
private fun PostcodeEntryStepEmptyPreview() {
    TownCrierTheme {
        PostcodeEntryStep(state = OnboardingUiState(), onPostcodeChange = {}, onSubmit = {})
    }
}

@Preview(name = "error", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun PostcodeEntryStepErrorPreview() {
    TownCrierTheme {
        PostcodeEntryStep(
            state =
                OnboardingUiState(
                    postcodeInput = "NOTAPOSTCODE",
                    postcodeError = DomainError.InvalidPostcode("NOTAPOSTCODE"),
                ),
            onPostcodeChange = {},
            onSubmit = {},
        )
    }
}
