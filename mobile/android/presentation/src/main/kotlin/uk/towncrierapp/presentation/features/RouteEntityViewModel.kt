package uk.towncrierapp.presentation.features

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.auth.DomainError

public data class RouteEntityUiState<T : Any>(
    val entity: T? = null,
    val error: DomainError? = null,
) {
    public val phase: ScreenPhase get() = screenPhase(entity != null, error == null, error)
}

/** The entity a destination was opened for: the one [held] in memory, or else read again with [fetch]. */
public class RouteEntityViewModel<T : Any>(
    held: T?,
    private val fetch: suspend () -> T,
) : ViewModel() {
    private val _uiState = MutableStateFlow(RouteEntityUiState(entity = held))
    public val uiState: StateFlow<RouteEntityUiState<T>> = _uiState.asStateFlow()

    private var loadJob: Job? = null

    init {
        if (held == null) load()
    }

    public fun load() {
        if (loadJob?.isActive == true) return
        _uiState.value = RouteEntityUiState()
        loadJob =
            viewModelScope.launch {
                _uiState.value =
                    try {
                        RouteEntityUiState(entity = fetch())
                    } catch (e: CancellationException) {
                        throw e
                    } catch (e: DomainError) {
                        RouteEntityUiState(error = e)
                    }
            }
    }
}
