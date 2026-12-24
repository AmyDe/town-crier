package uk.towncrierapp.presentation.features.notificationprefs

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.profile.DigestDay
import uk.towncrierapp.domain.profile.ServerProfile
import uk.towncrierapp.domain.profile.UserPreferences
import uk.towncrierapp.domain.profile.UserProfileRepository

/**
 * Global notification preferences, read with `GET /v1/me`. A change is optimistic, PATCHes the whole set and rolls
 * back on failure; nothing can be changed until a load has succeeded.
 */
public class NotificationPreferencesViewModel(
    private val userProfileRepository: UserProfileRepository,
) : ViewModel() {
    private val _uiState = MutableStateFlow(NotificationPreferencesUiState())
    public val uiState: StateFlow<NotificationPreferencesUiState> = _uiState.asStateFlow()

    private var loadJob: Job? = null
    private var saveJob: Job? = null

    public fun load() {
        if (loadJob?.isActive == true) return
        _uiState.value = NotificationPreferencesUiState()
        loadJob =
            viewModelScope.launch {
                // A read that overtook a write would show the value from before it.
                saveJob?.join()
                _uiState.value =
                    try {
                        loaded(userProfileRepository.fetchProfile())
                    } catch (e: CancellationException) {
                        throw e
                    } catch (e: DomainError) {
                        NotificationPreferencesUiState(isLoading = false, loadError = e)
                    }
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
        val previous = _uiState.value.preferences ?: return
        val next = transform(previous)
        _uiState.update { it.copy(preferences = next, saveError = null) }
        saveJob =
            viewModelScope.launch {
                try {
                    val updated = userProfileRepository.updatePreferences(next)
                    _uiState.update { it.copy(preferences = it.preferences?.let { updated.toPreferences() }) }
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    _uiState.update { it.copy(preferences = it.preferences?.let { previous }, saveError = e) }
                }
            }
    }
}

private fun loaded(profile: ServerProfile?): NotificationPreferencesUiState =
    NotificationPreferencesUiState(
        preferences = profile?.toPreferences(),
        isLoading = false,
        loadError = if (profile == null) DomainError.Unexpected("No profile") else null,
    )

private fun ServerProfile.toPreferences(): UserPreferences =
    UserPreferences(
        pushEnabled = pushEnabled,
        digestDay = digestDay,
        emailDigestEnabled = emailDigestEnabled,
        savedDecisionPush = savedDecisionPush,
        savedDecisionEmail = savedDecisionEmail,
    )
