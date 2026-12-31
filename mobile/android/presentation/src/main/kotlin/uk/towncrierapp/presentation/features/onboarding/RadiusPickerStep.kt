package uk.towncrierapp.presentation.features.onboarding

import android.content.res.Configuration
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Slider
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.tooling.preview.Preview
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.CustomShapeUpsellGraphic
import uk.towncrierapp.presentation.designsystem.components.FormColumn
import uk.towncrierapp.presentation.designsystem.components.LargeZoneWarning
import uk.towncrierapp.presentation.designsystem.components.PrimaryButton
import uk.towncrierapp.presentation.designsystem.components.UnlockLargerZonesChip
import uk.towncrierapp.presentation.features.watchzones.CustomShapeUpsellSection
import uk.towncrierapp.presentation.features.watchzones.RadiusFormatter

private const val RADIUS_STEP_METRES = 100f

/** The radius slider and, on a tier that allows it, the way into drawing a custom shape. */
@Composable
internal fun RadiusPickerStep(
    state: OnboardingUiState,
    onRadiusChange: (Float) -> Unit,
    onConfirmClick: () -> Unit,
    onDrawCustomShapeClick: () -> Unit,
    modifier: Modifier = Modifier,
    onViewPlans: (() -> Unit)? = null,
    onViewCustomShapePlans: (() -> Unit)? = null,
) {
    FormColumn(
        modifier = modifier,
        actions = {
            PrimaryButton(text = stringResource(R.string.onboarding_continue_button), onClick = onConfirmClick)
        },
    ) {
        Text(
            text = stringResource(R.string.onboarding_radius_title),
            style = MaterialTheme.typography.headlineMedium,
            color = MaterialTheme.colorScheme.onBackground,
        )
        Text(
            text = stringResource(R.string.onboarding_radius_subtitle),
            style = MaterialTheme.typography.bodyLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        Text(text = RadiusFormatter.format(state.radiusMetres.toDouble()), style = TownCrierTheme.bodyEmphasis)
        val radiusLabel = stringResource(R.string.radius_content_description)
        val spokenRadius = RadiusFormatter.spoken(state.radiusMetres.toDouble())
        Slider(
            value = state.radiusMetres,
            onValueChange = onRadiusChange,
            valueRange = state.minRadiusMetres..state.maxRadiusMetres,
            steps = radiusSliderSteps(state.minRadiusMetres, state.maxRadiusMetres),
            modifier =
                Modifier.semantics {
                    contentDescription = radiusLabel
                    stateDescription = spokenRadius
                },
        )
        Row(modifier = Modifier.fillMaxWidth()) {
            Text(
                text = RadiusFormatter.format(state.minRadiusMetres.toDouble()),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Spacer(modifier = Modifier.weight(1f))
            Text(
                text = RadiusFormatter.format(state.maxRadiusMetres.toDouble()),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
        if (state.canUnlockLargerRadius && onViewPlans != null) {
            UnlockLargerZonesChip(onClick = onViewPlans)
        }
        if (state.allowsCustomBoundary) {
            CustomShapeAvailableCard(onClick = onDrawCustomShapeClick)
        } else if (onViewCustomShapePlans != null) {
            CustomShapeUpsellSection(onViewPlans = onViewCustomShapePlans)
        }
        if (state.showsLargeZoneWarning) {
            LargeZoneWarning()
        }
    }
}

@Composable
private fun CustomShapeAvailableCard(
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier =
            modifier
                .fillMaxWidth()
                .heightIn(min = TownCrierSpacing.xxl)
                .clickable(role = Role.Button, onClick = onClick),
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs),
    ) {
        CustomShapeUpsellGraphic()
        Text(
            text = stringResource(R.string.onboarding_custom_shape_available_title),
            style = TownCrierTheme.bodyEmphasis,
            color = MaterialTheme.colorScheme.onSurface,
        )
        Text(
            text = stringResource(R.string.onboarding_custom_shape_available_body),
            style = MaterialTheme.typography.bodySmall,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
    }
}

/** 100 m steps between [min] and [max] (design-language radius slider spec). */
private fun radiusSliderSteps(
    min: Float,
    max: Float,
): Int = (((max - min) / RADIUS_STEP_METRES).toInt() - 1).coerceAtLeast(0)

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun RadiusPickerStepPreview() {
    TownCrierTheme {
        RadiusPickerStep(
            state = OnboardingUiState(radiusMetres = 1_500f, maxRadiusMetres = 2_000f),
            onRadiusChange = {},
            onConfirmClick = {},
            onDrawCustomShapeClick = {},
        )
    }
}

@Preview(name = "warning")
@Composable
private fun RadiusPickerStepWarningPreview() {
    TownCrierTheme {
        RadiusPickerStep(
            state =
                OnboardingUiState(
                    radiusMetres = 2_500f,
                    maxRadiusMetres = 5_000f,
                ),
            onRadiusChange = {},
            onConfirmClick = {},
            onDrawCustomShapeClick = {},
        )
    }
}

@Preview(name = "custom-shape entitled")
@Composable
private fun RadiusPickerStepEntitledPreview() {
    TownCrierTheme {
        RadiusPickerStep(
            state =
                OnboardingUiState(
                    radiusMetres = 2_500f,
                    maxRadiusMetres = 10_000f,
                    allowsCustomBoundary = true,
                ),
            onRadiusChange = {},
            onConfirmClick = {},
            onDrawCustomShapeClick = {},
        )
    }
}
