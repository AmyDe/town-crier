package uk.towncrierapp.presentation.features.watchzones

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Slider
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme

/** The radius written out, a slider in 100 m steps over [range], and the two ends of it. */
@Composable
internal fun RadiusSlider(
    radiusMetres: Float,
    range: ClosedFloatingPointRange<Float>,
    onRadiusChange: (Float) -> Unit,
    modifier: Modifier = Modifier,
    label: String = stringResource(R.string.radius_content_description),
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
        Text(text = RadiusFormatter.format(radiusMetres.toDouble()), style = TownCrierTheme.bodyEmphasis)
        val spoken = RadiusFormatter.spoken(radiusMetres.toDouble())
        Slider(
            value = radiusMetres,
            onValueChange = onRadiusChange,
            valueRange = range,
            steps = radiusSliderSteps(range.start, range.endInclusive),
            modifier =
                Modifier.semantics {
                    contentDescription = label
                    stateDescription = spoken
                },
        )
        Row(modifier = Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween) {
            RadiusEnd(range.start)
            RadiusEnd(range.endInclusive)
        }
    }
}

@Composable
private fun RadiusEnd(metres: Float) {
    Text(
        text = RadiusFormatter.format(metres.toDouble()),
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}

/** 100 m steps between [min] and [max] (design-language radius slider spec). */
private fun radiusSliderSteps(
    min: Float,
    max: Float,
): Int = (((max - min) / RADIUS_STEP_METRES).toInt() - 1).coerceAtLeast(0)

private const val RADIUS_STEP_METRES = 100f
