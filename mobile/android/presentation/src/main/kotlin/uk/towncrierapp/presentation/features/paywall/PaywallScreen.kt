package uk.towncrierapp.presentation.features.paywall

import android.Manifest
import android.os.Build
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Refresh
import androidx.compose.material.icons.filled.Warning
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.res.stringResource
import androidx.lifecycle.compose.collectAsStateWithLifecycle
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.designsystem.TownCrierSpacing
import uk.towncrierapp.presentation.designsystem.TownCrierTheme
import uk.towncrierapp.presentation.designsystem.components.CentredMessage
import uk.towncrierapp.presentation.designsystem.components.ListSkeleton
import uk.towncrierapp.presentation.designsystem.components.PrimaryButton
import uk.towncrierapp.presentation.subscriptions.openSubscriptionManagement

/** The plans, over whatever opened them. */
@Composable
public fun PaywallRoute(
    viewModel: PaywallViewModel,
    onClose: () -> Unit,
    onPrivacyPolicyClick: () -> Unit,
    onTermsOfServiceClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    val state by viewModel.uiState.collectAsStateWithLifecycle()
    val context = LocalContext.current
    val permissionLauncher = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {}

    LaunchedEffect(viewModel) { viewModel.loadIfNeeded() }
    LaunchedEffect(state.isNotificationPromptDue) {
        if (state.isNotificationPromptDue && Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU) {
            permissionLauncher.launch(Manifest.permission.POST_NOTIFICATIONS)
            viewModel.onNotificationPromptShown()
        }
    }

    PaywallScreen(
        state = state,
        actions =
            PaywallActions(
                onRetry = viewModel::load,
                onSelectPeriod = viewModel::selectPeriod,
                onBuy = viewModel::buy,
                onRestore = viewModel::restore,
            ),
        onClose = onClose,
        onPrivacyPolicyClick = onPrivacyPolicyClick,
        onTermsOfServiceClick = onTermsOfServiceClick,
        modifier = modifier,
    )
    PaywallPrompts(
        prompt = state.prompt,
        onDismiss = viewModel::dismissPrompt,
        onManage = {
            viewModel.dismissPrompt()
            openSubscriptionManagement(context, state.heldSubscriptionProductId)
        },
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
internal fun PaywallScreen(
    state: PaywallUiState,
    actions: PaywallActions,
    onClose: () -> Unit,
    onPrivacyPolicyClick: () -> Unit,
    onTermsOfServiceClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    Scaffold(
        modifier = modifier,
        topBar = {
            TopAppBar(
                title = { Text(stringResource(R.string.paywall_screen_title)) },
                navigationIcon = {
                    IconButton(onClick = onClose) {
                        Icon(
                            imageVector = Icons.AutoMirrored.Filled.ArrowBack,
                            contentDescription = stringResource(R.string.back_content_description),
                        )
                    }
                },
            )
        },
        bottomBar = { LegalLinks(onPrivacyPolicyClick, onTermsOfServiceClick) },
    ) { contentPadding ->
        val content = Modifier.fillMaxWidth().padding(contentPadding)
        when {
            state.isLoading -> {
                ListSkeleton(modifier = content, header = { PaywallHeader() })
            }

            state.loadFailed -> {
                LoadFailed(state, actions, content)
            }

            else -> {
                PaywallPlans(state, actions, content)
            }
        }
    }
}

@Composable
private fun LoadFailed(
    state: PaywallUiState,
    actions: PaywallActions,
    modifier: Modifier = Modifier,
) {
    CentredMessage(
        icon = Icons.Filled.Warning,
        iconTint = TownCrierTheme.colors.statusRejected,
        title = stringResource(R.string.paywall_error_title),
        message = stringResource(R.string.paywall_error_message),
        modifier = modifier,
        header = { PaywallHeader() },
    ) {
        PrimaryButton(
            text = stringResource(R.string.paywall_try_again),
            onClick = actions.onRetry,
            icon = Icons.Filled.Refresh,
        )
        RestoreButton(state, actions.onRestore)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun LegalLinks(
    onPrivacyPolicyClick: () -> Unit,
    onTermsOfServiceClick: () -> Unit,
    modifier: Modifier = Modifier,
) {
    FlowRow(
        modifier = modifier.fillMaxWidth().navigationBarsPadding().padding(horizontal = TownCrierSpacing.md),
        horizontalArrangement = Arrangement.Center,
        itemVerticalAlignment = Alignment.CenterVertically,
    ) {
        TextButton(onClick = onPrivacyPolicyClick) { Text(stringResource(R.string.paywall_privacy)) }
        TextButton(onClick = onTermsOfServiceClick) { Text(stringResource(R.string.paywall_terms)) }
    }
}
