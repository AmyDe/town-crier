package uk.towncrierapp.presentation.features.pushnudge

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.combine
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.launchIn
import kotlinx.coroutines.flow.onEach
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.notifications.NotificationPermission
import uk.towncrierapp.domain.notifications.NotificationPermissionStatus
import uk.towncrierapp.domain.subscriptions.SubscriptionTier

/** [status] is `null` when there is no nudge to show, and is otherwise never granted. */
public data class PushNudgeUiState(
    val status: NotificationPermissionStatus? = null,
)

/** Nudges a paying account whose instant alerts cannot arrive. Silent where [isPushAvailable] is false. */
public class PushNudgeViewModel(
    private val permission: NotificationPermission,
    tier: StateFlow<SubscriptionTier>,
    isPushAvailable: Boolean,
) : ViewModel() {
    private val status = MutableStateFlow<NotificationPermissionStatus?>(null)
    private val _uiState = MutableStateFlow(PushNudgeUiState())
    public val uiState: StateFlow<PushNudgeUiState> = _uiState.asStateFlow()

    init {
        combine(status, tier) { current, plan ->
            PushNudgeUiState(
                current.takeIf {
                    isPushAvailable && plan != SubscriptionTier.FREE && it != NotificationPermissionStatus.GRANTED
                },
            )
        }.onEach { _uiState.value = it }
            .launchIn(viewModelScope)
        tier.drop(1).onEach { refresh() }.launchIn(viewModelScope)
    }

    /** For each time the screen comes to the front. */
    public fun refresh() {
        viewModelScope.launch { status.value = permission.status() }
    }

    /** Call when the system permission dialog has closed, whatever the answer. */
    public fun onPermissionRequested() {
        viewModelScope.launch {
            permission.recordRequest()
            refresh()
        }
    }
}
