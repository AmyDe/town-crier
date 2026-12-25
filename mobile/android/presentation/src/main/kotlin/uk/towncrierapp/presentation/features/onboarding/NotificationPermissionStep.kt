package uk.towncrierapp.presentation.features.onboarding

import android.content.res.Configuration
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Email
import androidx.compose.material.icons.filled.Notifications
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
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

/** Free-tier users are never shown the OS permission prompt, because free accounts get no pushes. */
@Composable
internal fun NotificationPermissionStep(
    state: OnboardingUiState,
    onEnableClick: () -> Unit,
    onSkipClick: () -> Unit,
    onFinishClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    FormColumn(
        modifier = modifier,
        horizontalAlignment = Alignment.CenterHorizontally,
        isCentred = true,
        actions = { NotificationActions(state, onEnableClick, onSkipClick, onFinishClick) },
    ) {
        StepGlyph(if (state.hasInstantAlertEntitlement) Icons.Filled.Notifications else Icons.Filled.Email)
        Text(
            text = stringResource(R.string.onboarding_notifications_title),
            style = MaterialTheme.typography.headlineMedium,
            color = MaterialTheme.colorScheme.onBackground,
            textAlign = TextAlign.Center,
        )
        Text(
            text =
                stringResource(
                    if (state.hasInstantAlertEntitlement) {
                        R.string.onboarding_notifications_paid_body
                    } else {
                        R.string.onboarding_notifications_free_body
                    },
                ),
            style = MaterialTheme.typography.bodyLarge,
            color = MaterialTheme.colorScheme.onSurfaceVariant,
            textAlign = TextAlign.Center,
        )
        if (!state.hasInstantAlertEntitlement) {
            Text(
                text = stringResource(R.string.onboarding_notifications_free_plans_note),
                style = MaterialTheme.typography.bodySmall,
                color = MaterialTheme.colorScheme.onSurfaceVariant,
                textAlign = TextAlign.Center,
            )
        }
    }
}

@Composable
private fun NotificationActions(
    state: OnboardingUiState,
    onEnableClick: () -> Unit,
    onSkipClick: () -> Unit,
    onFinishClick: () -> Unit,
) {
    if (state.hasInstantAlertEntitlement) {
        PrimaryButton(
            text = stringResource(R.string.onboarding_notifications_enable_button),
            onClick = onEnableClick,
            enabled = !state.isBusy,
        )
        TextButton(onClick = onSkipClick, enabled = !state.isBusy) {
            Text(stringResource(R.string.onboarding_notifications_skip_button), textAlign = TextAlign.Center)
        }
    } else {
        PrimaryButton(
            text = stringResource(R.string.onboarding_notifications_finish_button),
            onClick = onFinishClick,
            enabled = !state.isBusy,
        )
    }
}

@Preview(name = "paid tier")
@Composable
private fun NotificationPermissionStepPaidPreview() {
    TownCrierTheme {
        NotificationPermissionStep(
            state = OnboardingUiState(hasInstantAlertEntitlement = true),
            onEnableClick = {},
            onSkipClick = {},
            onFinishClick = {},
        )
    }
}

@Preview(name = "free tier", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun NotificationPermissionStepFreePreview() {
    TownCrierTheme {
        NotificationPermissionStep(
            state = OnboardingUiState(hasInstantAlertEntitlement = false),
            onEnableClick = {},
            onSkipClick = {},
            onFinishClick = {},
        )
    }
}
