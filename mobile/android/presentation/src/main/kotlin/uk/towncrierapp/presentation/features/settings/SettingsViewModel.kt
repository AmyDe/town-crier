package uk.towncrierapp.presentation.features.settings

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.launchIn
import kotlinx.coroutines.flow.onEach
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import uk.towncrierapp.domain.auth.AuthenticationService
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.devicetoken.DeviceTokenRepository
import uk.towncrierapp.domain.profile.UserProfileRepository
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.appearance.AppearanceCoordinator
import uk.towncrierapp.presentation.designsystem.Appearance

/**
 * Bundles the sign-out-adjacent dependencies so [SettingsViewModel]'s
 * constructor stays under detekt's parameter threshold. A `null`
 * [deviceTokenRepository] makes every device-token removal a no-op.
 */
public class SettingsSignOutSupport(
    public val deviceTokenRepository: DeviceTokenRepository? = null,
    public val onSigningOut: () -> Unit = {},
    public val onSignOutFailed: () -> Unit = {},
    public val onSignedOut: suspend () -> Unit = {},
)

/**
 * Drives the Settings screen: account display, the four-way appearance
 * picker, sign-out, and account deletion (UK GDPR Art. 17 ordering — see
 * [confirmDeleteAccount]).
 */
public class SettingsViewModel(
    private val authenticationService: AuthenticationService,
    private val userProfileRepository: UserProfileRepository,
    private val appearanceCoordinator: AppearanceCoordinator,
    tier: StateFlow<SubscriptionTier>,
    appVersion: String,
    private val signOutSupport: SettingsSignOutSupport = SettingsSignOutSupport(),
) : ViewModel() {
    private var isSigningOut = false

    private val _uiState =
        MutableStateFlow(SettingsUiState(subscriptionTier = tier.value, appVersion = appVersion))
    public val uiState: StateFlow<SettingsUiState> = _uiState.asStateFlow()

    init {
        appearanceCoordinator.appearance
            .onEach { appearance -> _uiState.update { it.copy(appearance = appearance) } }
            .launchIn(viewModelScope)
        tier
            .onEach { value -> _uiState.update { it.copy(subscriptionTier = value) } }
            .launchIn(viewModelScope)
    }

    /** Loads account display fields from the current session. [uk.towncrierapp.domain.auth.UserProfile.email] may legitimately be blank (SIWA). */
    @Suppress("SwallowedException")
    // Offline, the account rows stay blank; the rest of the screen still works.
    public fun load() {
        viewModelScope.launch {
            _uiState.update { it.copy(isLoading = true) }
            val session =
                try {
                    authenticationService.currentSession()
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    null
                }
            _uiState.update {
                it.copy(
                    isLoading = false,
                    email = session?.userProfile?.email,
                    name = session?.userProfile?.name,
                    authMethod = session?.userProfile?.authMethod,
                )
            }
        }
    }

    /** Persists the choice via [AppearanceCoordinator] and restyles the whole app immediately — see [uiState]'s [SettingsUiState.appearance]. */
    public fun setAppearance(value: Appearance) {
        viewModelScope.launch { appearanceCoordinator.setAppearance(value) }
    }

    public fun requestAccountDeletion() {
        _uiState.update { it.copy(isShowingDeleteConfirmation = true) }
    }

    public fun cancelAccountDeletion() {
        _uiState.update { it.copy(isShowingDeleteConfirmation = false, deletionError = null) }
    }

    /**
     * UK GDPR Art. 17 ordering (non-negotiable):
     * 1. `DELETE /v1/me` must succeed FIRST — on failure, an inline retryable
     *    error is shown and the user stays signed in.
     * 2. Only on success: a best-effort device-token removal (never blocks
     *    on failure).
     * 3. Local wipe via [AuthenticationService.deleteAccount], then the browser sign-out.
     * 4. The account always ends signed out, whether or not the browser step worked. The client
     *    never calls Auth0's management API directly; the server cascades it.
     */
    @Suppress("SwallowedException", "TooGenericExceptionCaught")
    // The account no longer exists, so no failure after the server delete may keep it signed in.
    public fun confirmDeleteAccount() {
        _uiState.update { it.copy(isShowingDeleteConfirmation = false, isDeletingAccount = true, deletionError = null) }
        viewModelScope.launch {
            try {
                userProfileRepository.deleteAccount()
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                _uiState.update { it.copy(isDeletingAccount = false, deletionError = e) }
                return@launch
            }
            signOutSupport.onSigningOut()
            try {
                removeDeviceTokenBestEffort()
                authenticationService.deleteAccount()
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                // Swallowed: local credentials are already cleared.
            } finally {
                withContext(NonCancellable) { signOutSupport.onSignedOut() }
            }
            _uiState.update { it.copy(isDeletingAccount = false) }
        }
    }

    /** Signs out, keeping the session and setting [SettingsUiState.signOutFailed] if the browser sign-out fails. */
    @Suppress("SwallowedException", "TooGenericExceptionCaught")
    // Any failure is shown the same way; none may crash the app.
    public fun signOut() {
        if (isSigningOut) return
        isSigningOut = true
        _uiState.update { it.copy(signOutFailed = false) }
        viewModelScope.launch {
            var signedOut = false
            try {
                signOutSupport.onSigningOut()
                removeDeviceTokenBestEffort()
                authenticationService.logout()
                signOutSupport.onSignedOut()
                signedOut = true
            } catch (e: CancellationException) {
                throw e
            } catch (e: Exception) {
                _uiState.update { it.copy(signOutFailed = true) }
            } finally {
                if (!signedOut) signOutSupport.onSignOutFailed()
                isSigningOut = false
            }
        }
    }

    /**
     * Fetches the full GDPR data export (`GET /v1/me/data`) and publishes the
     * raw server bytes, unmodified, for the Route to hand to the share
     * sheet. A second call while one is already in flight is ignored.
     */
    public fun exportData() {
        if (_uiState.value.isExporting) return
        _uiState.update { it.copy(isExporting = true, exportError = null, exportedData = null) }
        viewModelScope.launch {
            try {
                val bytes = userProfileRepository.exportData()
                _uiState.update { it.copy(isExporting = false, exportedData = ExportedData(bytes)) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                _uiState.update { it.copy(isExporting = false, exportError = e) }
            }
        }
    }

    /** Clears the shareable artifact once the share sheet has been dismissed. */
    public fun dismissExportShare() {
        _uiState.update { it.copy(exportedData = null) }
    }

    /** Clears the export error once its message has been shown. */
    public fun dismissExportError() {
        _uiState.update { it.copy(exportError = null) }
    }

    @Suppress("SwallowedException", "TooGenericExceptionCaught")
    // Best-effort: a missing or failing device-token removal must never
    // block sign-out or account deletion.
    private suspend fun removeDeviceTokenBestEffort() {
        try {
            signOutSupport.deviceTokenRepository?.removeDeviceToken()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            // Swallowed: see the KDoc above.
        }
    }
}
