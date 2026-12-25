package uk.towncrierapp.presentation.features.onboarding

import android.content.res.Configuration
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import uk.towncrierapp.domain.watchzones.Coordinate
import uk.towncrierapp.domain.watchzones.WatchZoneBoundary
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.FormColumn
import uk.towncrierapp.presentation.designsystem.components.LargeZoneWarning
import uk.towncrierapp.presentation.designsystem.components.PrimaryButton
import uk.towncrierapp.presentation.errors.errorMessageText
import uk.towncrierapp.presentation.features.watchzones.PolygonDrawingSection
import uk.towncrierapp.presentation.features.watchzones.WatchZoneShapeEvent

/**
 * Step reached only via [OnboardingViewModel.selectCustomShape] or
 * [OnboardingViewModel.reconcileTierAfterCustomShapeUpgrade], reusing the
 * editor's [PolygonDrawingSection]. [onConfirmClick] is enabled from three points.
 */
@Composable
internal fun BoundaryDrawingStep(
    state: OnboardingUiState,
    onShapeEvent: (WatchZoneShapeEvent) -> Unit,
    onConfirmClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val coordinate = state.geocodedCoordinate
    FormColumn(
        modifier = modifier,
        actions = {
            PrimaryButton(
                text = stringResource(R.string.onboarding_continue_button),
                onClick = onConfirmClick,
                enabled = state.polygonVertices.size >= WatchZoneBoundary.MIN_VERTICES,
            )
        },
    ) {
        Text(
            text = stringResource(R.string.onboarding_boundary_drawing_title),
            style = MaterialTheme.typography.headlineMedium,
            color = MaterialTheme.colorScheme.onBackground,
        )
        Text(
            text = stringResource(R.string.onboarding_boundary_drawing_subtitle),
            style = MaterialTheme.typography.bodyLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
        )
        if (coordinate != null) {
            PolygonDrawingSection(
                vertices = state.polygonVertices,
                centre = coordinate,
                onShapeEvent = onShapeEvent,
                showsInstructions = false,
            )
        }
        state.boundaryError?.let { error ->
            Text(
                text = errorMessageText(error),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.error,
            )
        }
        if (state.showsLargeZoneWarning) {
            LargeZoneWarning()
        }
    }
}

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun BoundaryDrawingStepPreview() {
    TownCrierTheme {
        BoundaryDrawingStep(
            state =
                OnboardingUiState(
                    geocodedCoordinate = Coordinate(51.5074, -0.1278),
                    polygonVertices =
                        listOf(
                            Coordinate(51.5074, -0.1278),
                            Coordinate(51.5090, -0.1260),
                            Coordinate(51.5074, -0.1240),
                        ),
                ),
            onShapeEvent = {},
            onConfirmClick = {},
        )
    }
}
