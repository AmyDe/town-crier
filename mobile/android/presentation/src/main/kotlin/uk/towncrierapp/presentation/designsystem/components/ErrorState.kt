package uk.towncrierapp.presentation.designsystem.components

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Lock
import androidx.compose.material.icons.filled.NoAccounts
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material.icons.filled.WifiOff
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.PreviewLightDark
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.isRetryable
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.errors.errorMessageText
import uk.towncrierapp.presentation.errors.userCopy

/** Stands in for content that could not be loaded. "Try Again" appears only for an error worth retrying. */
@Composable
internal fun ErrorState(
    error: DomainError,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
    header: (@Composable () -> Unit)? = null,
) {
    val copy = error.userCopy()
    val glyph = errorGlyph(error)
    CentredMessage(
        icon = glyph.icon(),
        iconTint =
            if (glyph == ErrorGlyph.NO_CONNECTION) {
                TownCrierTheme.colors.statusPending
            } else {
                TownCrierTheme.colors.statusRejected
            },
        title = stringResource(copy.titleRes),
        message = errorMessageText(error),
        modifier = modifier,
        header = header,
    ) {
        if (error.isRetryable) {
            PrimaryButton(
                text = stringResource(R.string.error_try_again),
                onClick = onRetry,
                icon = Icons.Filled.Refresh,
            )
        }
    }
}

private fun ErrorGlyph.icon(): ImageVector =
    when (this) {
        ErrorGlyph.NO_CONNECTION -> Icons.Filled.WifiOff
        ErrorGlyph.SESSION_EXPIRED -> Icons.Filled.Lock
        ErrorGlyph.SIGN_IN_FAILED -> Icons.Filled.NoAccounts
        ErrorGlyph.WARNING -> Icons.Filled.Warning
    }

/** An error reported beside content that is still on screen. */
@Composable
internal fun ErrorNotice(
    error: DomainError,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(
        modifier = modifier.fillMaxWidth().padding(horizontal = TownCrierSpacing.md, vertical = TownCrierSpacing.sm),
    ) {
        Text(
            text = errorMessageText(error),
            style = MaterialTheme.typography.bodyMedium,
            color = MaterialTheme.colorScheme.error,
            modifier = Modifier.politeLiveRegion(),
        )
        if (error.isRetryable) {
            TextButton(onClick = onRetry) { Text(stringResource(R.string.error_try_again)) }
        }
    }
}

@PreviewLightDark
@Composable
private fun ErrorStatePreview() {
    TownCrierTheme {
        ErrorState(error = DomainError.NetworkUnavailable, onRetry = {})
    }
}
