package uk.towncrierapp.presentation.designsystem.components

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.key
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing

/**
 * Stays above the form, so a failure shows at every scroll position. A screen reader announces it, and announces it
 * again each time [failureCount] changes.
 */
@Composable
internal fun ErrorBanner(
    message: String,
    failureCount: Int,
    modifier: Modifier = Modifier,
) {
    // Compose tells accessibility services about a new live region, but not about one whose text stays the same.
    key(failureCount) {
        Surface(
            modifier = modifier.fillMaxWidth(),
            shape = MaterialTheme.shapes.medium,
            color = MaterialTheme.colorScheme.errorContainer,
            contentColor = MaterialTheme.colorScheme.onErrorContainer,
        ) {
            Row(
                modifier =
                    Modifier
                        .padding(TownCrierSpacing.md)
                        .semantics(mergeDescendants = true) { liveRegion = LiveRegionMode.Assertive },
                horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
            ) {
                Icon(imageVector = Icons.Filled.Warning, contentDescription = null)
                Text(text = message, style = MaterialTheme.typography.bodyLarge, modifier = Modifier.weight(1f))
            }
        }
    }
}
