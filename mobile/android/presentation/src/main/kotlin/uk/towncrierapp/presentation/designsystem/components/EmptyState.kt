package uk.towncrierapp.presentation.designsystem.components

import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.FindInPage
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.tooling.preview.PreviewLightDark
import uk.towncrierapp.presentation.designsystem.TownCrierTheme

/** Stands in for a list with nothing in it, with an optional single next action. */
@Composable
internal fun EmptyState(
    icon: ImageVector,
    title: String,
    message: String,
    modifier: Modifier = Modifier,
    header: (@Composable () -> Unit)? = null,
    actionLabel: String? = null,
    onAction: () -> Unit = {},
) {
    CentredMessage(
        icon = icon,
        iconTint = TownCrierTheme.colors.textTertiary,
        title = title,
        message = message,
        modifier = modifier,
        header = header,
    ) {
        if (actionLabel != null) PrimaryButton(text = actionLabel, onClick = onAction)
    }
}

@PreviewLightDark
@Composable
private fun EmptyStatePreview() {
    TownCrierTheme {
        EmptyState(icon = Icons.Filled.FindInPage, title = "No Applications", message = "Nothing here yet.")
    }
}
