package uk.towncrierapp.presentation.features.webhooks

import android.content.Context
import android.net.Uri
import androidx.browser.customtabs.CustomTabsIntent
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.text.KeyboardActions
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.text.selection.SelectionContainer
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.Button
import androidx.compose.material3.ButtonDefaults
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.ClipEntry
import androidx.compose.ui.platform.Clipboard
import androidx.compose.ui.platform.LocalClipboard
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.input.ImeAction
import androidx.compose.ui.text.input.KeyboardCapitalization
import androidx.compose.ui.text.input.KeyboardType
import uk.towncrierapp.domain.webhooks.SigningSecret
import uk.towncrierapp.domain.webhooks.WebhookFormat
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.SectionHeader

private const val DOCS_URL = "https://towncrierapp.uk/developers/webhooks"
private const val URL_MAX_LINES = 6

@Composable
internal fun FormSection(
    state: WebhookUiState,
    actions: WebhookFormActions,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
        Text(text = stringResource(R.string.webhooks_intro), style = MaterialTheme.typography.bodyLarge)
        // Not single line, so that a long address wraps. The keyboard still offers Done.
        OutlinedTextField(
            value = state.url,
            onValueChange = { actions.onUrlChange(it.replace("\n", "")) },
            modifier = Modifier.fillMaxWidth(),
            label = { Text(stringResource(R.string.webhooks_url_label)) },
            placeholder = { Text(stringResource(R.string.webhooks_url_placeholder)) },
            maxLines = URL_MAX_LINES,
            keyboardOptions =
                KeyboardOptions(
                    capitalization = KeyboardCapitalization.None,
                    autoCorrectEnabled = false,
                    keyboardType = KeyboardType.Uri,
                    imeAction = ImeAction.Done,
                ),
            keyboardActions = KeyboardActions(onDone = { actions.onSave() }),
        )
        FormatPicker(selected = state.format, onSelected = actions.onFormatChange)
        SaveButton(enabled = state.canSave, onClick = actions.onSave)
        DocsLink()
    }
}

@Composable
private fun FormatPicker(
    selected: WebhookFormat?,
    onSelected: (WebhookFormat) -> Unit,
) {
    var expanded by rememberSaveable { mutableStateOf(false) }
    Row(
        modifier =
            Modifier
                .fillMaxWidth()
                .heightIn(min = TownCrierSpacing.xxl)
                .clickable(role = Role.DropdownList) { expanded = true }
                .padding(vertical = TownCrierSpacing.xs),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(
            text = stringResource(R.string.webhooks_format_label),
            style = MaterialTheme.typography.bodyLarge,
            modifier = Modifier.weight(1f).padding(end = TownCrierSpacing.md),
        )
        Text(
            text = stringResource(formatNameRes(selected)),
            style = MaterialTheme.typography.labelLarge,
            color = MaterialTheme.colorScheme.primary,
        )
        DropdownMenu(expanded = expanded, onDismissRequest = { expanded = false }) {
            WebhookFormat.entries.forEach { format ->
                DropdownMenuItem(
                    text = { Text(stringResource(formatNameRes(format))) },
                    onClick = {
                        onSelected(format)
                        expanded = false
                    },
                    trailingIcon = {
                        if (format == selected) Icon(imageVector = Icons.Filled.Check, contentDescription = null)
                    },
                )
            }
        }
    }
}

// PrimaryButton's faded disabled state is unreadable on a light form.
@Composable
private fun SaveButton(
    enabled: Boolean,
    onClick: () -> Unit,
) {
    Button(
        onClick = onClick,
        enabled = enabled,
        modifier = Modifier.fillMaxWidth().heightIn(min = TownCrierSpacing.xxl),
        shape = MaterialTheme.shapes.medium,
        colors =
            ButtonDefaults.buttonColors(
                disabledContainerColor = TownCrierTheme.colors.amberMuted,
                disabledContentColor = MaterialTheme.colorScheme.onSurfaceVariant,
            ),
    ) {
        Text(text = stringResource(R.string.webhooks_save), style = TownCrierTheme.bodyEmphasis)
    }
}

@Composable
internal fun DocsLink(modifier: Modifier = Modifier) {
    val context = LocalContext.current
    TextButton(onClick = { openDocs(context) }, modifier = modifier) {
        Text(stringResource(R.string.webhooks_docs_link))
    }
}

private fun openDocs(context: Context) {
    CustomTabsIntent.Builder().build().launchUrl(context, Uri.parse(DOCS_URL))
}

@Composable
internal fun SecretSection(
    state: WebhookUiState,
    actions: WebhookFormActions,
    modifier: Modifier = Modifier,
) {
    val secret = state.secret ?: return
    Column(modifier = modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        if (state.showsSecret) {
            RevealedSecret(secret = secret, onCopy = actions.onCopySecret)
        } else {
            TextButton(onClick = actions.onRevealSecret) { Text(stringResource(R.string.webhooks_view_secret)) }
            Footnote(stringResource(R.string.webhooks_secret_note))
        }
    }
}

@Composable
private fun RevealedSecret(
    secret: SigningSecret,
    onCopy: () -> Unit,
) {
    SectionHeader(stringResource(R.string.webhooks_secret_label))
    SensitiveSelection {
        Text(text = secret.value, style = TownCrierTheme.mono)
    }
    TextButton(onClick = onCopy) { Text(stringResource(R.string.webhooks_copy_secret)) }
    Footnote(stringResource(R.string.webhooks_secret_once))
}

/** Selectable text whose copies carry the same mark as the Copy button's. */
@Composable
private fun SensitiveSelection(content: @Composable () -> Unit) {
    val system = LocalClipboard.current
    val sensitive =
        remember(system) {
            object : Clipboard by system {
                override suspend fun setClipEntry(clipEntry: ClipEntry?) {
                    clipEntry?.clipData?.markSensitive()
                    system.setClipEntry(clipEntry)
                }
            }
        }
    CompositionLocalProvider(LocalClipboard provides sensitive) {
        SelectionContainer(content = content)
    }
}

@Composable
internal fun Footnote(text: String) {
    Text(
        text = text,
        style = MaterialTheme.typography.bodySmall,
        color = MaterialTheme.colorScheme.onSurfaceVariant,
    )
}
