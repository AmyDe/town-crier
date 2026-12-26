package uk.towncrierapp.presentation.features.saved

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.applications.ApplicationStatus
import uk.towncrierapp.domain.applications.SavedApplicationRepository
import uk.towncrierapp.domain.auth.DomainError

public class SavedListViewModel(
    private val repository: SavedApplicationRepository,
) : ViewModel() {
    private val _uiState = MutableStateFlow(SavedListUiState())
    public val uiState: StateFlow<SavedListUiState> = _uiState.asStateFlow()

    private var loadJob: Job? = null

    /** Re-reads the list, keeping what is on screen until it arrives. */
    public fun load() {
        if (loadJob?.isActive == true) return
        fetch()
    }

    /** Supersedes any [load] in flight; ignored while a refresh is already running. */
    public fun refresh() {
        if (_uiState.value.isRefreshing) return
        loadJob?.cancel()
        _uiState.update { it.copy(isRefreshing = true) }
        fetch()
    }

    private fun fetch() {
        _uiState.update { it.copy(isLoading = true, error = null) }
        loadJob =
            viewModelScope.launch {
                try {
                    val saved = repository.savedApplications()
                    _uiState.update {
                        it.copy(savedApplications = saved, isLoading = false, isRefreshing = false, hasLoaded = true)
                    }
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    _uiState.update { it.copy(isLoading = false, isRefreshing = false, hasLoaded = false, error = e) }
                }
            }
    }

    /** `null` shows every (non-legacy) saved application. */
    public fun selectFilter(status: ApplicationStatus?) {
        _uiState.update { it.copy(filter = status) }
    }
}
