package uk.towncrierapp.presentation.features.notificationprefs

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.NonCancellable
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.notifications.NotificationPermission
import uk.towncrierapp.domain.profile.DigestDay
import uk.towncrierapp.domain.profile.ServerProfile
import uk.towncrierapp.domain.profile.UserPreferences
import uk.towncrierapp.domain.profile.UserProfileRepository
import uk.towncrierapp.domain.watchzones.WatchZoneRepository

/**
 * Global notification preferences, read with `GET /v1/me`. A change shows at once and PATCHes the whole set, one save
 * at a time. If the latest save fails, the screen goes back to what the server last accepted. Nothing can be changed
 * until a load has succeeded.
 *
 * A change is still sent after the screen is left, unless [isAccountActive] says that its account has gone: the request
 * would otherwise act for whoever is signed in by then.
 */
public class NotificationPreferencesViewModel(
    private val userProfileRepository: UserProfileRepository,
    private val watchZoneRepository: WatchZoneRepository,
    private val notificationPermission: NotificationPermission,
    private val isAccountActive: () -> Boolean,
) : ViewModel() {
    private val _uiState = MutableStateFlow(NotificationPreferencesUiState())
    public val uiState: StateFlow<NotificationPreferencesUiState> = _uiState.asStateFlow()

    private var loadJob: Job? = null
    private var saveJob: Job? = null
    private var saveNumber = 0
    private var accepted: UserPreferences? = null

    public fun load() {
        refreshPermission()
        countZones()
        if (loadJob?.isActive == true) return
        _uiState.update { it.copy(preferences = null, isLoading = true, loadError = null, saveError = null) }
        loadJob =
            viewModelScope.launch {
                // A read that overtook a write would show the value from before it.
                saveJob?.join()
                try {
                    val profile = userProfileRepository.fetchProfile()
                    accepted = profile?.toPreferences()
                    _uiState.update {
                        it.copy(
                            preferences = accepted,
                            isLoading = false,
                            loadError = if (profile == null) DomainError.Unexpected("No profile") else null,
                        )
                    }
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    _uiState.update { it.copy(isLoading = false, loadError = e) }
                }
            }
    }

    @Suppress("SwallowedException")
    // The row then shows no number.
    private fun countZones() {
        viewModelScope.launch {
            val count =
                try {
                    watchZoneRepository.zones().size
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    null
                }
            _uiState.update { it.copy(zoneCount = count, isCountingZones = false) }
        }
    }

    /** For a return from system settings, where the permission may have changed. */
    public fun refreshPermission() {
        viewModelScope.launch {
            val status = notificationPermission.status()
            _uiState.update { it.copy(permission = status) }
        }
    }

    /** Call when the system permission dialog has closed, whatever the answer. */
    public fun onPermissionRequested() {
        viewModelScope.launch {
            notificationPermission.recordRequest()
            refreshPermission()
        }
    }

    public fun setSavedDecisionPush(value: Boolean) {
        persist { it.copy(savedDecisionPush = value) }
    }

    public fun setSavedDecisionEmail(value: Boolean) {
        persist { it.copy(savedDecisionEmail = value) }
    }

    public fun setEmailDigestEnabled(value: Boolean) {
        persist { it.copy(emailDigestEnabled = value) }
    }

    public fun setDigestDay(value: DigestDay) {
        persist { it.copy(digestDay = value) }
    }

    private fun persist(transform: (UserPreferences) -> UserPreferences) {
        val next = transform(_uiState.value.preferences ?: return)
        _uiState.update { it.copy(preferences = next, saveError = null) }
        val earlier = saveJob
        val number = ++saveNumber
        saveJob =
            viewModelScope.launch {
                // A change once made is sent, even if this ViewModel is cleared while it waits its turn.
                withContext(NonCancellable) {
                    earlier?.join()
                    if (isAccountActive()) send(next, number)
                }
            }
    }

    private suspend fun send(
        next: UserPreferences,
        number: Int,
    ) {
        try {
            val updated = userProfileRepository.updatePreferences(next).toPreferences()
            accepted = updated
            if (number == saveNumber) show(updated)
        } catch (e: CancellationException) {
            throw e
        } catch (e: DomainError) {
            // A later save sends everything again, so only the latest one's failure matters.
            if (number == saveNumber) {
                accepted?.let(::show)
                _uiState.update { it.copy(saveError = e) }
            }
        }
    }

    // A reload in progress has cleared the preferences, and its read replaces them.
    private fun show(preferences: UserPreferences) {
        _uiState.update { it.copy(preferences = it.preferences?.let { preferences }) }
    }
}

private fun ServerProfile.toPreferences(): UserPreferences =
    UserPreferences(
        pushEnabled = pushEnabled,
        digestDay = digestDay,
        emailDigestEnabled = emailDigestEnabled,
        savedDecisionPush = savedDecisionPush,
        savedDecisionEmail = savedDecisionEmail,
    )
