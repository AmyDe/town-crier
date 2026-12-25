package uk.towncrierapp.presentation.features.anonymous

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.distinctUntilChanged
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.first
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.anonymous.AnonymousArea
import uk.towncrierapp.domain.anonymous.AnonymousAreaRepository
import uk.towncrierapp.domain.anonymous.PublicApplicationRepository
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.presentation.features.ScreenPhase
import uk.towncrierapp.presentation.features.screenPhase

public data class AnonymousApplicationListUiState(
    val areaName: String? = null,
    val applications: List<PlanningApplication> = emptyList(),
    val isLoading: Boolean = true,
    val isRefreshing: Boolean = false,
    val error: DomainError? = null,
) {
    public val phase: ScreenPhase get() = screenPhase(applications.isNotEmpty(), isLoading, error)
}

/** The signed-out Applications tab: one page around the stored area, in the server's order. */
public class AnonymousApplicationListViewModel(
    private val repository: PublicApplicationRepository,
    private val areas: AnonymousAreaRepository,
) : ViewModel() {
    private val _uiState = MutableStateFlow(AnonymousApplicationListUiState())
    public val uiState: StateFlow<AnonymousApplicationListUiState> = _uiState.asStateFlow()

    private var loadJob: Job? = null
    private var shownArea: AnonymousArea? = null

    init {
        viewModelScope.launch {
            // The first value is the area that the screen's own first load reads.
            areas.area
                .distinctUntilChanged()
                .drop(1)
                .collect { load() }
        }
    }

    public fun load() {
        read(isRefresh = false)
    }

    public fun refresh() {
        read(isRefresh = true)
    }

    private fun read(isRefresh: Boolean) {
        viewModelScope.launch {
            val area = areas.area.first() ?: return@launch
            // The newest area wins: only a read of the same one is left to finish.
            if (loadJob?.isActive == true && shownArea == area) return@launch
            loadJob?.cancel()
            val isSameArea = shownArea == null || shownArea == area
            shownArea = area
            _uiState.update {
                val kept = if (isSameArea) it.applications else emptyList()
                it.copy(
                    areaName = area.name,
                    applications = kept,
                    isLoading = kept.isEmpty() && !isRefresh,
                    isRefreshing = isRefresh,
                    error = null,
                )
            }
            loadJob = viewModelScope.launch { show(area) }
        }
    }

    private suspend fun show(area: AnonymousArea) {
        try {
            val applications = repository.nearby(area.centre, area.radiusMetres)
            _uiState.update { it.copy(applications = applications, isLoading = false, isRefreshing = false) }
        } catch (e: CancellationException) {
            throw e
        } catch (e: DomainError) {
            _uiState.update {
                it.copy(applications = emptyList(), error = e, isLoading = false, isRefreshing = false)
            }
        }
    }
}
