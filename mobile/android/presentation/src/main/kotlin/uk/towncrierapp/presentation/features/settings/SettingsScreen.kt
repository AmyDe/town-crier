package uk.towncrierapp.presentation.features.settings

import android.content.Context
import android.content.Intent
import android.content.res.Configuration
import androidx.annotation.StringRes
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.consumeWindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Scaffold
import androidx.compose.material3.SnackbarHost
import androidx.compose.material3.SnackbarHostState
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.tooling.preview.Preview
import androidx.core.content.FileProvider
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.domain.auth.AuthMethod
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.subscriptions.openSubscriptionManagement
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.Appearance
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.FormColumn
import uk.towncrierapp.presentation.errors.errorMessageText
import uk.towncrierapp.presentation.links.rememberLinkReporter
import java.io.File

/** The Settings screen. Sections come from [SettingsSection], in that order. */
@Composable
public fun SettingsRoute(
    viewModel: SettingsViewModel,
    exportViewModel: DataExportViewModel,
    onBack: () -> Unit,
    onNotificationPreferencesClick: () -> Unit,
    onViewPlansClick: () -> Unit,
    onWebhooksClick: () -> Unit,
    onPrivacyPolicyClick: () -> Unit,
    onTermsOfServiceClick: () -> Unit,
    onRateAppClick: () -> Boolean,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val export by exportViewModel.uiState.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val snackbarHost = remember { SnackbarHostState() }
    val report = rememberLinkReporter(snackbarHost)

    LaunchedEffect(Unit) { viewModel.load() }

    LaunchedEffect(export.file) {
        export.file?.let { file ->
            shareExport(context, file)
            exportViewModel.shareShown()
        }
    }

    SettingsScreen(
        state = state,
        export = export,
        onBack = onBack,
        onAppearanceSelected = viewModel::setAppearance,
        onNotificationPreferencesClick = onNotificationPreferencesClick,
        onViewPlansClick = onViewPlansClick,
        onWebhooksClick = onWebhooksClick,
        onPrivacyPolicyClick = onPrivacyPolicyClick,
        onTermsOfServiceClick = onTermsOfServiceClick,
        onExportDataClick = exportViewModel::export,
        onExportErrorDismiss = exportViewModel::dismissError,
        onSignOutClick = viewModel::signOut,
        onDeleteAccountClick = viewModel::requestAccountDeletion,
        onCancelDeleteAccount = viewModel::cancelAccountDeletion,
        onConfirmDeleteAccount = viewModel::confirmDeleteAccount,
        onRateAppClick = { report(onRateAppClick()) },
        modifier = modifier,
        snackbarHost = snackbarHost,
    )
}

@Composable
internal fun SettingsScreen(
    state: SettingsUiState,
    export: DataExportUiState,
    onBack: () -> Unit,
    onAppearanceSelected: (Appearance) -> Unit,
    onNotificationPreferencesClick: () -> Unit,
    onViewPlansClick: () -> Unit,
    onWebhooksClick: () -> Unit,
    onPrivacyPolicyClick: () -> Unit,
    onTermsOfServiceClick: () -> Unit,
    onExportDataClick: () -> Unit,
    onExportErrorDismiss: () -> Unit,
    onSignOutClick: () -> Unit,
    onDeleteAccountClick: () -> Unit,
    onCancelDeleteAccount: () -> Unit,
    onConfirmDeleteAccount: () -> Unit,
    onRateAppClick: () -> Unit,
    modifier: Modifier = Modifier,
    snackbarHost: SnackbarHostState = remember { SnackbarHostState() },
) {
    SettingsScaffold(onBack = onBack, snackbarHost = snackbarHost, modifier = modifier) {
        SettingsSection.entries.forEach { section ->
            when (section) {
                SettingsSection.ACCOUNT -> {
                    AccountSection(email = state.email, name = state.name, authMethod = state.authMethod)
                }

                SettingsSection.APPEARANCE -> {
                    AppearanceSection(selected = state.appearance, onSelected = onAppearanceSelected)
                }

                SettingsSection.NOTIFICATIONS -> {
                    NotificationsSection(onPreferencesClick = onNotificationPreferencesClick)
                }

                SettingsSection.WEBHOOKS -> {
                    WebhooksSection(onClick = onWebhooksClick)
                }

                SettingsSection.SUBSCRIPTION -> {
                    val context = LocalContext.current
                    SubscriptionSection(
                        state = state,
                        onViewPlansClick = onViewPlansClick,
                        onManageClick = { openSubscriptionManagement(context, state.playSubscriptionProductId) },
                    )
                }

                SettingsSection.ATTRIBUTION -> {
                    AttributionSection()
                }

                SettingsSection.LEGAL -> {
                    LegalSection(
                        onPrivacyPolicyClick = onPrivacyPolicyClick,
                        onTermsOfServiceClick = onTermsOfServiceClick,
                        isExporting = export.isExporting,
                        onExportDataClick = onExportDataClick,
                    )
                }

                SettingsSection.SIGN_OUT -> {
                    SignOutSection(
                        isDeletingAccount = state.isDeletingAccount,
                        deletionError = state.deletionError,
                        signOutFailed = state.signOutFailed,
                        onSignOutClick = onSignOutClick,
                        onDeleteAccountClick = onDeleteAccountClick,
                        onRetryDeleteAccount = onConfirmDeleteAccount,
                    )
                }

                SettingsSection.ABOUT -> {
                    AboutSection(appVersion = state.appVersion, onRateAppClick = onRateAppClick)
                }
            }
        }
    }

    export.error?.let { error -> ExportFailedDialog(error = error, onDismiss = onExportErrorDismiss) }

    if (state.isShowingDeleteConfirmation) {
        DeleteAccountConfirmationDialog(
            warning = state.deletionWarning,
            onConfirm = onConfirmDeleteAccount,
            onDismiss = onCancelDeleteAccount,
        )
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun SettingsScaffold(
    onBack: () -> Unit,
    snackbarHost: SnackbarHostState,
    modifier: Modifier = Modifier,
    content: @Composable ColumnScope.() -> Unit,
) {
    Scaffold(
        modifier = modifier,
        snackbarHost = { SnackbarHost(snackbarHost) },
        topBar = {
            TopAppBar(
                title = { Text(stringResource(R.string.settings_title)) },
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
            content = content,
        )
    }
}

@Composable
private fun ExportFailedDialog(
    error: DomainError,
    onDismiss: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.settings_export_failed_title)) },
        text = {
            Text(
                if (error is DomainError.Unexpected) {
                    stringResource(R.string.settings_export_failed_message)
                } else {
                    errorMessageText(error)
                },
            )
        },
        confirmButton = {
            TextButton(onClick = onDismiss) { Text(stringResource(R.string.settings_ok_button)) }
        },
    )
}

@Composable
private fun DeleteAccountConfirmationDialog(
    warning: DeletionWarning?,
    onConfirm: () -> Unit,
    onDismiss: () -> Unit,
) {
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(stringResource(R.string.settings_delete_confirm_title)) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(TownCrierSpacing.sm)) {
                Text(stringResource(R.string.settings_delete_confirm_message))
                warning?.let { Text(stringResource(it.textRes)) }
            }
        },
        confirmButton = {
            TextButton(onClick = onConfirm) {
                Text(stringResource(R.string.settings_delete_confirm_button), color = MaterialTheme.colorScheme.error)
            }
        },
        dismissButton = {
            TextButton(onClick = onDismiss) { Text(stringResource(R.string.settings_delete_cancel_button)) }
        },
    )
}

private val DeletionWarning.textRes: Int
    @StringRes
    get() =
        when (this) {
            DeletionWarning.WEBSITE_SUBSCRIPTION -> R.string.settings_delete_warning_website
            DeletionWarning.LIFETIME -> R.string.settings_delete_warning_website_lifetime
            DeletionWarning.APP_STORE_SUBSCRIPTION -> R.string.settings_delete_warning_app_store
            DeletionWarning.GOOGLE_PLAY_SUBSCRIPTION -> R.string.settings_delete_warning_google_play
        }

private fun shareExport(
    context: Context,
    file: File,
) {
    val uri = FileProvider.getUriForFile(context, "${context.packageName}.fileprovider", file)
    val sendIntent =
        Intent(Intent.ACTION_SEND).apply {
            type = "application/json"
            putExtra(Intent.EXTRA_STREAM, uri)
            addFlags(Intent.FLAG_GRANT_READ_URI_PERMISSION)
        }
    context.startActivity(Intent.createChooser(sendIntent, null))
}

@Preview(name = "light")
@Preview(name = "dark", uiMode = Configuration.UI_MODE_NIGHT_YES)
@Composable
private fun SettingsScreenPreview() {
    TownCrierTheme {
        SettingsScreen(
            state =
                SettingsUiState(
                    isLoading = false,
                    email = "resident@example.test",
                    name = "Resident",
                    authMethod = AuthMethod.EMAIL_PASSWORD,
                    subscriptionTier = SubscriptionTier.PERSONAL,
                    appVersion = "1.0.0",
                ),
            export = DataExportUiState(),
            onBack = {},
            onAppearanceSelected = {},
            onNotificationPreferencesClick = {},
            onViewPlansClick = {},
            onWebhooksClick = {},
            onPrivacyPolicyClick = {},
            onTermsOfServiceClick = {},
            onExportDataClick = {},
            onExportErrorDismiss = {},
            onSignOutClick = {},
            onDeleteAccountClick = {},
            onCancelDeleteAccount = {},
            onConfirmDeleteAccount = {},
            onRateAppClick = {},
        )
    }
}

@Preview(name = "SIWA — blank email")
@Composable
private fun SettingsScreenSiwaPreview() {
    TownCrierTheme {
        SettingsScreen(
            state =
                SettingsUiState(
                    isLoading = false,
                    email = "",
                    authMethod = AuthMethod.APPLE,
                    appVersion = "1.0.0",
                ),
            export = DataExportUiState(),
            onBack = {},
            onAppearanceSelected = {},
            onNotificationPreferencesClick = {},
            onViewPlansClick = {},
            onWebhooksClick = {},
            onPrivacyPolicyClick = {},
            onTermsOfServiceClick = {},
            onExportDataClick = {},
            onExportErrorDismiss = {},
            onSignOutClick = {},
            onDeleteAccountClick = {},
            onCancelDeleteAccount = {},
            onConfirmDeleteAccount = {},
            onRateAppClick = {},
        )
    }
}
