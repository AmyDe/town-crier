package uk.towncrierapp.presentation.features.onboarding

import android.content.res.Configuration
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.tooling.preview.Preview
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.FormColumn
import uk.towncrierapp.presentation.designsystem.components.PrimaryButton

@Composable
internal fun WelcomeStep(
    onGetStartedClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    FormColumn(
        modifier = modifier,
        horizontalAlignment = Alignment.CenterHorizontally,
        isCentred = true,
        actions = {
            PrimaryButton(text = stringResource(R.string.onboarding_welcome_get_started), onClick = onGetStartedClick)
        },
    ) {
        StepGlyph(Icons.Filled.Notifications)
        Text(
            text = stringResource(R.string.onboarding_welcome_title),
            style = MaterialTheme.typography.headlineLarge,
            color = MaterialTheme.colorScheme.onBackground,
            textAlign = TextAlign.Center,
        )
        Text(
            text = stringResource(R.string.onboarding_welcome_subtitle),
            style = MaterialTheme.typography.bodyLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
        )
    }
}

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun WelcomeStepPreview() {
    TownCrierTheme {
        WelcomeStep(onGetStartedClick = {}, modifier = Modifier.fillMaxSize())
    }
}
