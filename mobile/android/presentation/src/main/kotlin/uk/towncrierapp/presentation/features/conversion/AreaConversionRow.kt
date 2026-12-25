package uk.towncrierapp.presentation.features.conversion

import android.content.res.Configuration
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Close
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.noticeCard

/** The Zones tab's reminder of an area saved before signing in, and the way to delete that area. */
@Composable
public fun AreaConversionRow(viewModel: AreaConversionViewModel) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    if (state.showsRow) {
        AreaConversionRowContent(onAddClick = viewModel::openSheet, onDismissClick = viewModel::requestDiscard)
    }
    if (state.isConfirmingDiscard) {
        AlertDialog(
            // Leaving the dialog any other way keeps the area.
            onDismissRequest = viewModel::keepForLater,
            title = { Text(stringResource(R.string.conversion_discard_title)) },
            text = { Text(stringResource(R.string.conversion_discard_message)) },
            confirmButton = {
                TextButton(onClick = viewModel::discard) {
                    Text(
                        text = stringResource(R.string.conversion_discard_confirm),
                        color = MaterialTheme.colorScheme.error,
                    )
                }
            },
            dismissButton = {
                TextButton(onClick = viewModel::keepForLater) {
                    Text(stringResource(R.string.conversion_discard_keep))
                }
            },
        )
    }
}

@Composable
private fun AreaConversionRowContent(
    onAddClick: () -> Unit,
    onDismissClick: () -> Unit,
) {
    Row(
        modifier =
            Modifier
                .fillMaxWidth()
                .padding(horizontal = TownCrierSpacing.md, vertical = TownCrierSpacing.sm)
                .noticeCard()
                .padding(start = TownCrierSpacing.md, top = TownCrierSpacing.sm, bottom = TownCrierSpacing.sm),
        verticalAlignment = Alignment.Top,
    ) {
        Column(modifier = Modifier.weight(1f)) {
            Text(text = stringResource(R.string.conversion_row_title), style = MaterialTheme.typography.bodyLarge)
            TextButton(onClick = onAddClick, modifier = Modifier.heightIn(min = 48.dp)) {
                Text(stringResource(R.string.conversion_row_action))
            }
        }
        IconButton(onClick = onDismissClick) {
            Icon(
                imageVector = Icons.Filled.Close,
                contentDescription = stringResource(R.string.conversion_row_dismiss_description),
            )
        }
    }
}

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Preview(name = "200% font", fontScale = 2f, widthDp = 360)
@Composable
private fun AreaConversionRowPreview() {
    TownCrierTheme {
        Surface { AreaConversionRowContent(onAddClick = {}, onDismissClick = {}) }
    }
}
