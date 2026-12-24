package uk.towncrierapp.presentation.designsystem.components

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextAlign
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
) {
    val copy = error.userCopy()
    Column(
        modifier = modifier.verticalScroll(rememberScrollState()).padding(TownCrierSpacing.xl),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.md, Alignment.CenterVertically),
    ) {
        Text(
            text = stringResource(copy.titleRes),
            style = MaterialTheme.typography.titleMedium,
            textAlign = TextAlign.Center,
            modifier = Modifier.semantics { heading() },
        )
        Text(
            text = stringResource(copy.messageRes, *copy.messageArgs.toTypedArray()),
            style = MaterialTheme.typography.bodyLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
        )
        if (error.isRetryable) {
            PrimaryButton(text = stringResource(R.string.error_try_again), onClick = onRetry)
        }
    }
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
