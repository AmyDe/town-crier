package uk.towncrierapp.presentation.features.pushnudge

import android.Manifest
import android.os.Build
import androidx.activity.compose.LocalActivity
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.NotificationsActive
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import androidx.lifecycle.compose.LifecycleResumeEffect
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.domain.notifications.NotificationPermissionStatus
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.notifications.openNotificationSettings

/** The notification nudge, which takes no space when there is nothing to say. */
@Composable
public fun PushNudgeRoute(
    viewModel: PushNudgeViewModel,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val activity = LocalActivity.current
    val permissionLauncher =
        rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) { isGranted ->
            viewModel.onPermissionRequested()
            // After two refusals Android answers without a dialog, so settings are the only way left.
            if (!isGranted &&
                Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU &&
                activity?.shouldShowRequestPermissionRationale(Manifest.permission.POST_NOTIFICATIONS) == false
            ) {
                openNotificationSettings(context)
            }
        }
    LifecycleResumeEffect(viewModel) {
        viewModel.refresh()
        onPauseOrDispose {}
    }
    val status = state.status ?: return
    PushNudgeBanner(
        status = status,
        onClick = {
            if (status == NotificationPermissionStatus.NOT_DETERMINED &&
                Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU
            ) {
                permissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
            } else {
                openNotificationSettings(context)
            }
        },
        modifier = modifier,
    )
}

@Composable
internal fun PushNudgeBanner(
    status: NotificationPermissionStatus,
    onClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val isDenied = status == NotificationPermissionStatus.DENIED
    Surface(
        modifier =
            modifier
                .fillMaxWidth()
                .padding(start = TownCrierSpacing.md, end = TownCrierSpacing.md, top = TownCrierSpacing.sm),
        color = MaterialTheme.colorScheme.primaryContainer,
        contentColor = MaterialTheme.colorScheme.onPrimaryContainer,
        shape = MaterialTheme.shapes.medium,
    ) {
        Row(
            modifier = Modifier.padding(TownCrierSpacing.md),
            horizontalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm),
        ) {
            Icon(imageVector = Icons.Filled.NotificationsActive, contentDescription = null)
            Column(modifier = Modifier.weight(1f)) {
                Text(
                    text = stringResource(if (isDenied) R.string.push_nudge_denied else R.string.push_nudge_off),
                    style = MaterialTheme.typography.bodyLarge,
                )
                TextButton(onClick = onClick) {
                    Text(
                        stringResource(
                            if (isDenied) R.string.push_nudge_open_settings else R.string.push_nudge_turn_on,
                        ),
                    )
                }
            }
        }
    }
}

@Preview
@Composable
private fun PushNudgeBannerPreview() {
    TownCrierTheme {
        PushNudgeBanner(status = NotificationPermissionStatus.NOT_DETERMINED, onClick = {})
    }
}
