package uk.towncrierapp.presentation.features.notificationprefs

import android.Manifest
import android.content.pm.PackageManager
import android.content.res.Configuration
import android.os.Build
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Check
import androidx.compose.material3.Card
import androidx.compose.material3.CardDefaults
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.tooling.preview.Preview
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.domain.profile.DigestDay
import uk.towncrierapp.domain.profile.UserPreferences
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.ErrorState
import uk.towncrierapp.presentation.designsystem.components.FormColumn
import uk.towncrierapp.presentation.designsystem.components.SectionHeader
import uk.towncrierapp.presentation.designsystem.components.ToggleRow
import uk.towncrierapp.presentation.errors.errorMessageText
import uk.towncrierapp.presentation.features.ScreenPhase

@Composable
public fun NotificationPreferencesRoute(
    viewModel: NotificationPreferencesViewModel,
    onBack: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val isPushPermissionGranted =
        Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU ||
            ContextCompat.checkSelfPermission(context, Manifest.permission.POST_NOTIFICATIONS) ==
            PackageManager.PERMISSION_GRANTED

    NotificationPreferencesScreen(
        state = state,
        isPushPermissionGranted = isPushPermissionGranted,
        onBack = onBack,
        onSavedDecisionPushChange = viewModel::setSavedDecisionPush,
        onSavedDecisionEmailChange = viewModel::setSavedDecisionEmail,
        onEmailDigestEnabledChange = viewModel::setEmailDigestEnabled,
        onDigestDayChange = viewModel::setDigestDay,
        onRetry = viewModel::load,
        modifier = modifier,
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun NotificationPreferencesScreen(
    state: NotificationPreferencesUiState,
    isPushPermissionGranted: Boolean,
    onBack: () -> Unit,
    onSavedDecisionPushChange: (Boolean) -> Unit,
    onSavedDecisionEmailChange: (Boolean) -> Unit,
    onEmailDigestEnabledChange: (Boolean) -> Unit,
    onDigestDayChange: (DigestDay) -> Unit,
    onRetry: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Scaffold(
        modifier = modifier,
        topBar = {
            TopAppBar(
                title = { Text(stringResource(R.string.notification_prefs_title)) },
                navigationIcon = {
                    IconButton(onClick = onBack) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                            contentDescription = stringResource(R.string.back_content_description),
                        )
                    }
                },
            )
        },
    ) { contentPadding ->
        FormColumn(
            modifier = Modifier.padding(contentPadding).consumeWindowInsets(contentPadding).fillMaxSize(),
            contentPadding = PaddingValues(TownCrierSpacing.md),
            spacing = TownCrierSpacing.lg,
        ) {
            if (!isPushPermissionGranted) {
                PermissionBanner()
            }
            PreferencesBody(
                state = state,
                onSavedDecisionPushChange = onSavedDecisionPushChange,
                onSavedDecisionEmailChange = onSavedDecisionEmailChange,
                onEmailDigestEnabledChange = onEmailDigestEnabledChange,
                onDigestDayChange = onDigestDayChange,
                onRetry = onRetry,
            )
        }
    }
}

@Composable
private fun PreferencesBody(
    state: NotificationPreferencesUiState,
    onSavedDecisionPushChange: (Boolean) -> Unit,
    onSavedDecisionEmailChange: (Boolean) -> Unit,
    onEmailDigestEnabledChange: (Boolean) -> Unit,
    onDigestDayChange: (DigestDay) -> Unit,
    onRetry: () -> Unit,
) {
    val preferences = state.preferences
    val phase = state.phase
    if (phase is ScreenPhase.Failed) {
        // The form already scrolls, so the error takes only the height it needs.
        ErrorState(error = phase.error, onRetry = onRetry, modifier = Modifier.fillMaxWidth().heightIn(max = 480.dp))
    } else if (preferences == null) {
        Box(modifier = Modifier.fillMaxWidth(), contentAlignment = Alignment.Center) {
            CircularProgressIndicator()
        }
    } else {
        SavedApplicationsSection(
            savedDecisionPush = preferences.savedDecisionPush,
            savedDecisionEmail = preferences.savedDecisionEmail,
            onPushChange = onSavedDecisionPushChange,
            onEmailChange = onSavedDecisionEmailChange,
        )
        DigestSection(
            emailDigestEnabled = preferences.emailDigestEnabled,
            digestDay = preferences.digestDay,
            onEmailDigestEnabledChange = onEmailDigestEnabledChange,
            onDigestDayChange = onDigestDayChange,
        )
        state.saveError?.let { error ->
            Text(
                text = errorMessageText(error),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.error,
            )
        }
    }
}

@Composable
private fun PermissionBanner(modifier: Modifier = Modifier) {
    Card(
        modifier = modifier.fillMaxWidth(),
        colors = CardDefaults.cardColors(containerColor = MaterialTheme.colorScheme.errorContainer),
    ) {
        Column(
            modifier = Modifier.padding(TownCrierSpacing.md),
            verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs),
        ) {
            Text(
                text = stringResource(R.string.notification_prefs_permission_banner_title),
                style = MaterialTheme.typography.titleSmall,
                modifier = Modifier.semantics { heading() },
                color = MaterialTheme.colorScheme.onErrorContainer,
            )
            Text(
                text = stringResource(R.string.notification_prefs_permission_banner_body),
                style = MaterialTheme.typography.bodyMedium,
                color = MaterialTheme.colorScheme.onErrorContainer,
            )
        }
    }
}

@Composable
private fun SavedApplicationsSection(
    savedDecisionPush: Boolean,
    savedDecisionEmail: Boolean,
    onPushChange: (Boolean) -> Unit,
    onEmailChange: (Boolean) -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        SectionHeader(stringResource(R.string.notification_prefs_saved_applications_header))
        ToggleRow(
            label = stringResource(R.string.notification_prefs_saved_decision_push_label),
            spokenLabel = stringResource(R.string.saved_applications_push_content_description),
            checked = savedDecisionPush,
            onCheckedChange = onPushChange,
        )
        ToggleRow(
            label = stringResource(R.string.notification_prefs_saved_decision_email_label),
            spokenLabel = stringResource(R.string.saved_applications_email_content_description),
            checked = savedDecisionEmail,
            onCheckedChange = onEmailChange,
        )
    }
}

@Composable
private fun DigestSection(
    emailDigestEnabled: Boolean,
    digestDay: DigestDay,
    onEmailDigestEnabledChange: (Boolean) -> Unit,
    onDigestDayChange: (DigestDay) -> Unit,
    modifier: Modifier = Modifier,
) {
    Column(modifier = modifier, verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.xs)) {
        SectionHeader(stringResource(R.string.notification_prefs_digest_header))
        ToggleRow(
            label = stringResource(R.string.notification_prefs_email_digest_label),
            spokenLabel = stringResource(R.string.weekly_digest_content_description),
            checked = emailDigestEnabled,
            onCheckedChange = onEmailDigestEnabledChange,
        )
        DigestDayPicker(
            label = stringResource(R.string.notification_prefs_digest_day_label),
            selected = digestDay,
            onSelected = onDigestDayChange,
        )
    }
}

@Composable
private fun DigestDayPicker(
    label: String,
    selected: DigestDay,
    onSelected: (DigestDay) -> Unit,
    modifier: Modifier = Modifier,
) {
    var expanded by remember { mutableStateOf(false) }
    Row(
        modifier =
            modifier
                .fillMaxWidth()
                .heightIn(min = TownCrierSpacing.xxl)
                .clickable(role = Role.DropdownList) { expanded = true }
                .padding(vertical = TownCrierSpacing.xs),
        verticalAlignment = Alignment.CenterVertically,
        horizontalArrangement = Arrangement.SpaceBetween,
    ) {
        Text(
            text = label,
            style = MaterialTheme.typography.bodyLarge,
            modifier = Modifier.weight(1f).padding(end = TownCrierSpacing.md),
        )
        Text(
            text = selected.wireValue,
            style = MaterialTheme.typography.labelLarge,
            color = MaterialTheme.colorScheme.primary,
        )
        DropdownMenu(expanded = expanded, onDismissRequest = { expanded = false }) {
            DigestDay.entries.forEach { day ->
                DropdownMenuItem(
                    text = { Text(day.wireValue) },
                    onClick = {
                        onSelected(day)
                        expanded = false
                    },
                    trailingIcon = {
                        if (day == selected) Icon(imageVector = Icons.Filled.Check, contentDescription = null)
                    },
                )
            }
        }
    }
}

private val aPreviewPreferences =
    UserPreferences(
        pushEnabled = true,
        digestDay = DigestDay.MONDAY,
        emailDigestEnabled = true,
        savedDecisionPush = true,
        savedDecisionEmail = true,
    )

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun NotificationPreferencesScreenPreview() {
    TownCrierTheme {
        NotificationPreferencesScreen(
            state =
                NotificationPreferencesUiState(
                    preferences = aPreviewPreferences,
                    isLoading = false,
                ),
            isPushPermissionGranted = true,
            onBack = {},
            onSavedDecisionPushChange = {},
            onSavedDecisionEmailChange = {},
            onEmailDigestEnabledChange = {},
            onDigestDayChange = {},
            onRetry = {},
        )
    }
}

@Preview(name = "permission denied")
@Composable
private fun NotificationPreferencesScreenPermissionDeniedPreview() {
    TownCrierTheme {
        NotificationPreferencesScreen(
            state =
                NotificationPreferencesUiState(
                    preferences = aPreviewPreferences,
                    isLoading = false,
                ),
            isPushPermissionGranted = false,
            onBack = {},
            onSavedDecisionPushChange = {},
            onSavedDecisionEmailChange = {},
            onEmailDigestEnabledChange = {},
            onDigestDayChange = {},
            onRetry = {},
        )
    }
}
