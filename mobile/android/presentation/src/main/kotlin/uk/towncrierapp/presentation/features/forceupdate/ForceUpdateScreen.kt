package uk.towncrierapp.presentation.features.forceupdate

import android.content.res.Configuration
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.safeDrawingPadding
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.tooling.preview.Preview
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.FormColumn
import uk.towncrierapp.presentation.designsystem.components.PrimaryButton
import uk.towncrierapp.presentation.links.rememberLinkReporter

/** The Play Store listing to deep-link to: the real package id, never the `.dev`-suffixed one. */
public const val PLAY_STORE_URL: String = "https://play.google.com/store/apps/details?id=uk.towncrierapp.mobile"

/**
 * Full-screen, non-dismissable blocking update prompt. There is no back
 * button or skip action here by design — the app is unusable below the
 * server's minimum version.
 */
@Composable
public fun ForceUpdateScreen(
    onUpdateClick: () -> Boolean,
    modifier: Modifier = Modifier,
) {
    val snackbarHost = remember { SnackbarHostState() }
    val report = rememberLinkReporter(snackbarHost)
    Surface(modifier = modifier.fillMaxSize(), color = MaterialTheme.colorScheme.background) {
        FormColumn(
            modifier = Modifier.fillMaxSize().safeDrawingPadding(),
            contentPadding = PaddingValues(horizontal = TownCrierSpacing.lg, vertical = TownCrierSpacing.xxl),
            horizontalAlignment = Alignment.CenterHorizontally,
            isCentred = true,
        ) {
            Text(
                text = stringResource(R.string.force_update_title),
                style = MaterialTheme.typography.titleLarge,
                color = MaterialTheme.colorScheme.onBackground,
                textAlign = TextAlign.Center,
            )
            Text(
                text = stringResource(R.string.force_update_message),
                style = MaterialTheme.typography.bodyLarge,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                textAlign = TextAlign.Center,
            )
            PrimaryButton(
                text = stringResource(R.string.force_update_button),
                onClick = { report(onUpdateClick()) },
            )
        }
        Box(modifier = Modifier.fillMaxSize().safeDrawingPadding(), contentAlignment = Alignment.BottomCenter) {
            SnackbarHost(snackbarHost)
        }
    }
}

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun ForceUpdateScreenPreview() {
    TownCrierTheme {
        ForceUpdateScreen(onUpdateClick = { true })
    }
}
