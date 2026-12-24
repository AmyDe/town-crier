package uk.towncrierapp.presentation.sharing

import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.res.stringResource
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.presentation.errors.errorMessageText
import uk.towncrierapp.presentation.errors.userCopy

/** Says why an opened link showed nothing. */
@Composable
public fun LinkErrorDialog(
    error: DomainError,
    onDismiss: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(error.userCopy().titleRes)) },
        text = { Text(errorMessageText(error)) },
        confirmButton = {
            TextButton(onClick = onDismiss) { Text(stringResource(android.R.string.ok)) }
        },
    )
}
