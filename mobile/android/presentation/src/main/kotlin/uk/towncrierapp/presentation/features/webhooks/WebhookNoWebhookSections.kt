package uk.towncrierapp.presentation.features.webhooks

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.PrimaryButton
import uk.towncrierapp.presentation.designsystem.components.politeLiveRegion
import uk.towncrierapp.presentation.designsystem.noticeCard

@Composable
internal fun LoadingIndicator(modifier: Modifier = Modifier) {
    val loading = stringResource(R.string.webhooks_loading)
    Column(modifier = modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally) {
        CircularProgressIndicator(modifier = Modifier.semantics { contentDescription = loading })
    }
}

@Composable
internal fun LoadFailedSection(
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier.fillMaxWidth()) {
        Text(
            text = stringResource(R.string.webhooks_error_load),
            style = MaterialTheme.typography.bodyLarge,
            modifier = Modifier.politeLiveRegion(),
        )
        TextButton(onClick = onRetry) { Text(stringResource(R.string.webhooks_try_again)) }
    }
}

@Composable
internal fun UpsellSection(
    onOpenPage: (String) -> Unit,
    modifier: Modifier = Modifier,
    onViewPlans: (() -> Unit)? = null,
) {
    Column(modifier = modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.md)) {
        Text(
            text = stringResource(R.string.webhooks_upsell_heading),
            style = MaterialTheme.typography.titleLarge,
            modifier = Modifier.semantics { heading() },
        )
        Text(text = stringResource(R.string.webhooks_upsell_body), style = MaterialTheme.typography.bodyLarge)
        ExampleMessageCard()
        if (onViewPlans != null) {
            PrimaryButton(text = stringResource(R.string.webhooks_see_pro_plans), onClick = onViewPlans)
        }
        Footnote(stringResource(R.string.webhooks_upsell_footnote))
        DocsLink(onOpenPage)
    }
}

@Composable
private fun ExampleMessageCard() {
    val title = stringResource(R.string.webhooks_upsell_example_title)
    val lines =
        listOf(
            stringResource(R.string.webhooks_upsell_example_new_home),
            stringResource(R.string.webhooks_upsell_example_decision),
            stringResource(R.string.webhooks_upsell_example_new_office),
        )
    val spoken =
        stringResource(R.string.webhooks_upsell_example_label) + ", " + (listOf(title) + lines).joinToString(". ")
    Column(
        modifier =
            Modifier
                .fillMaxWidth()
                .noticeCard()
                .padding(TownCrierSpacing.md)
                .clearAndSetSemantics { contentDescription = spoken },
        verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
    ) {
        Text(text = title, style = TownCrierTheme.bodyEmphasis)
        lines.forEach { Text(text = it, style = MaterialTheme.typography.bodyMedium) }
    }
}
