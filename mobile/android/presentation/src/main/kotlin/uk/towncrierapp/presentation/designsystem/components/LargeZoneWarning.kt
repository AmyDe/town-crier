package uk.towncrierapp.presentation.designsystem.components

import android.content.res.Configuration
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.tooling.preview.Preview
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierRadius
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme

/**
 * Amber heads-up that a large watch zone is slower to browse. Notifications
 * are unaffected, so it reads as a warning, not an error.
 */
@Composable
public fun LargeZoneWarning(modifier: Modifier = Modifier) {
    // A screen reader hears the units in full.
    val spokenAdvice = stringResource(R.string.large_zone_warning_advice_spoken)
    Row(
        modifier =
            modifier
                .fillMaxWidth()
                .clip(RoundedCornerShape(TownCrierRadius.md))
                .background(TownCrierTheme.colors.amberMuted)
                .padding(TownCrierSpacing.md),
        horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        Icon(
            imageVector = Icons.Filled.Warning,
            contentDescription = null,
            tint = MaterialTheme.colorScheme.primary,
        )
        Column(verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
            Text(
                text = stringResource(R.string.large_zone_warning_title),
                style = TownCrierTheme.bodyEmphasis,
                color = MaterialTheme.colorScheme.onSurface,
            )
            Text(
                text = stringResource(R.string.large_zone_warning_speed),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
            Text(
                text = stringResource(R.string.large_zone_warning_advice),
                modifier =
                    Modifier.semantics { contentDescription = spokenAdvice },
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
            )
        }
    }
}

/** A spinner that adds the slow-load message, on its own surface so it stays legible over a map. */
@Composable
public fun LargeZoneAwareSpinner(
    showsLargeZoneMessage: Boolean,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier,
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        CircularProgressIndicator()
        if (showsLargeZoneMessage) {
            LargeZoneLoadingMessage(
                modifier =
                    Modifier
                        .clip(RoundedCornerShape(TownCrierRadius.md))
                        .background(MaterialTheme.colorScheme.surface)
                        .padding(TownCrierSpacing.md),
            )
        }
    }
}

/** Slow-load message shown while a large zone loads. */
@Composable
public fun LargeZoneLoadingMessage(modifier: Modifier = Modifier) {
    Text(
        text = stringResource(R.string.large_zone_loading_message),
        modifier = modifier,
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
        textAlign = TextAlign.Center,
    )
}

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun LargeZoneWarningPreview() {
    TownCrierTheme {
        Column {
            LargeZoneWarning(modifier = Modifier.padding(TownCrierSpacing.md))
            LargeZoneAwareSpinner(showsLargeZoneMessage = true, modifier = Modifier.padding(TownCrierSpacing.md))
        }
    }
}
