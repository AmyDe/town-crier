package uk.towncrierapp.presentation.features.paywall

import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.res.stringResource
import uk.towncrierapp.presentation.R

@Composable
internal fun PaywallPrompts(
    prompt: PaywallPrompt?,
    onDismiss: () -> Unit,
    onManage: () -> Unit,
) {
    when (prompt) {
        PaywallPrompt.CLAIMED_BY_ANOTHER_ACCOUNT -> {
            ClaimedPurchaseDialog(onDismiss)
        }

        PaywallPrompt.CANCEL_OLD_SUBSCRIPTION -> {
            AlertDialog(
                onDismissRequest = onDismiss,
                title = { Text(stringResource(R.string.paywall_cancel_old_title)) },
                text = { Text(stringResource(R.string.paywall_cancel_old_message)) },
                confirmButton = {
                    TextButton(onClick = onManage) { Text(stringResource(R.string.paywall_cancel_old_manage)) }
                },
                dismissButton = {
                    TextButton(onClick = onDismiss) { Text(stringResource(R.string.paywall_cancel_old_not_now)) }
                },
            )
        }

        null -> {
            Unit
        }
    }
}

/** Says a purchase belongs to another account, without naming it. */
@Composable
public fun ClaimedPurchaseDialog(onDismiss: () -> Unit) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.paywall_claimed_title)) },
        text = { Text(stringResource(R.string.paywall_claimed_message)) },
        confirmButton = { TextButton(onClick = onDismiss) { Text(stringResource(R.string.paywall_claimed_ok)) } },
    )
}
