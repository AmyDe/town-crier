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
import uk.towncrierapp.domain.devicetoken.PushRegistration
import uk.towncrierapp.domain.profile.UserProfileRepository
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.presentation.appearance.AppearanceCoordinator
import uk.towncrierapp.presentation.designsystem.Appearance

/** The sign-out dependencies of [SettingsViewModel]. A `null` [pushRegistration] leaves push alone. */
public class SettingsSignOutSupport(
    public val pushRegistration: PushRegistration? = null,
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
    private val plan: SettingsPlanSource,
    appVersion: String,
    private val signOutSupport: SettingsSignOutSupport = SettingsSignOutSupport(),
) : ViewModel() {
    private var isSigningOut = false

    private val _uiState =
        MutableStateFlow(SettingsUiState(subscriptionTier = plan.tier.value, appVersion = appVersion))
    public val uiState: StateFlow<SettingsUiState> = _uiState.asStateFlow()

    init {
        appearanceCoordinator.appearance
            .onEach { appearance -> _uiState.update { it.copy(appearance = appearance) } }
            .launchIn(viewModelScope)
        plan.tier
            .onEach { value -> _uiState.update { it.copy(subscriptionTier = value) } }
            .launchIn(viewModelScope)
    }

    /** Loads the account rows and who the plan is paid through. A blank email is normal for Apple sign-in. */
    @Suppress("SwallowedException")
    // Offline, the account rows stay blank; the rest of the screen still works.
    public fun load() {
        loadSubscriptionSource()
        loadPlayPurchases()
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

    @Suppress("SwallowedException")
    // A failed read keeps the last known source.
    private fun loadSubscriptionSource() {
        viewModelScope.launch {
            try {
                val profile = userProfileRepository.fetchProfile() ?: return@launch
                _uiState.update {
                    it.copy(
                        subscriptionSource = profile.subscriptionSource,
                        subscriptionAutoRenew = profile.subscriptionAutoRenew,
                        isInTrial = profile.subscriptionInTrial,
                    )
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                // See above.
            }
        }
    }

    private fun loadPlayPurchases() {
        viewModelScope.launch {
            val held = plan.playPurchases().filter { it.isUsable }
            _uiState.update { state ->
                state.copy(
                    playSubscriptionProductId = held.firstOrNull { !it.isLifetime }?.productId,
                    holdsPlayLifetime = held.any { it.isLifetime },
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
     * 2. Only on success: a best-effort push removal (never blocks on failure).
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
                launch { signOutSupport.pushRegistration?.signOutFailed() }
            } finally {
                if (!signedOut) signOutSupport.onSignOutFailed()
                isSigningOut = false
            }
        }
    }

    @Suppress("SwallowedException", "TooGenericExceptionCaught")
    // Best-effort: a missing or failing device-token removal must never
    // block sign-out or account deletion.
    private suspend fun removeDeviceTokenBestEffort() {
        try {
            signOutSupport.pushRegistration?.removeForSignOut()
        } catch (e: CancellationException) {
            throw e
        } catch (e: Exception) {
            // Swallowed: see the KDoc above.
        }
    }
}
