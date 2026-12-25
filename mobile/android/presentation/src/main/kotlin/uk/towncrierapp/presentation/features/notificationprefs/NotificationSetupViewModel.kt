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
import uk.towncrierapp.domain.notifications.NotificationPermission
import uk.towncrierapp.domain.notifications.NotificationPermissionStatus
import uk.towncrierapp.domain.watchzones.WatchZoneRepository

/** [permission] is `null` until read, and [zoneCount] stays `null` if the zones cannot be read. */
public data class NotificationSetupUiState(
    val permission: NotificationPermissionStatus? = null,
    val zoneCount: Int? = null,
    val isCountingZones: Boolean = true,
)

/** What surrounds the notification preferences: whether Android lets them arrive, and how many zones send them. */
public class NotificationSetupViewModel(
    private val watchZoneRepository: WatchZoneRepository,
    private val notificationPermission: NotificationPermission,
) : ViewModel() {
    private val _uiState = MutableStateFlow(NotificationSetupUiState())
    public val uiState: StateFlow<NotificationSetupUiState> = _uiState.asStateFlow()

    private var countJob: Job? = null

    @Suppress("SwallowedException") // The row then shows no number.
    public fun load() {
        refreshPermission()
        if (countJob?.isActive == true) return
        countJob =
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
}
