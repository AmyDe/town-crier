package uk.towncrierapp.presentation.features.applicationdetail

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationRepository
import uk.towncrierapp.domain.applications.SavedApplicationRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.presentation.sharing.ShareLinkCode
import uk.towncrierapp.presentation.sharing.ShareUrl

/** Drives the application detail screen: [initial] renders instantly, [refresh] replaces it, plus save/unsave. */
public class ApplicationDetailViewModel(
    private val repository: PlanningApplicationRepository,
    private val savedApplicationRepository: SavedApplicationRepository,
    initial: PlanningApplication,
    private val onSaved: suspend () -> Unit = {},
    private val onPortalOpened: suspend () -> Unit = {},
    private val newLinkCode: () -> String = ShareLinkCode::generate,
) : ViewModel() {
    private val _uiState =
        MutableStateFlow(ApplicationDetailUiState(application = initial, authoritySlug = initial.authority.slug))
    public val uiState: StateFlow<ApplicationDetailUiState> = _uiState.asStateFlow()

    private var refreshJob: Job? = null

    /** Opens the council's portal through [open], and reports it only if something showed the page. */
    public fun openPortal(
        url: String,
        open: (String) -> Boolean,
    ) {
        open(url)
        viewModelScope.launch { onPortalOpened() }
    }

    /** The link for one share, carrying a new code each time; `null` until the authority slug is known. */
    public fun makeShareLink(): String? {
        val state = _uiState.value
        val slug = state.authoritySlug ?: return null
        return ShareUrl.build(slug, state.application.id.name, newLinkCode())
    }

    /** Refreshes by id in the background, keeping what is shown if that fails. A second call while one is already in flight is ignored, not queued or restarted. */
    @Suppress("SwallowedException") // The cached application stays on screen.
    public fun refresh() {
        if (refreshJob?.isActive == true) return
        refreshJob =
            viewModelScope.launch {
                _uiState.update { it.copy(isRefreshing = true, error = null) }
                val id = _uiState.value.application.id
                try {
                    val fresh = repository.detail(id.authority, id.name)
                    _uiState.update {
                        it.copy(
                            application = fresh,
                            authoritySlug = fresh.authority.slug,
                            isRefreshing = false,
                        )
                    }
                } catch (e: CancellationException) {
                    throw e
                } catch (e: DomainError) {
                    _uiState.update { it.copy(isRefreshing = false) }
                }
            }
    }

    /** Resolves [ApplicationDetailUiState.isSaved] by comparing the RECONSTRUCTED id, never the raw wire uid. */
    @Suppress("SwallowedException")
    public fun checkSavedState() {
        viewModelScope.launch {
            try {
                val currentId = _uiState.value.application.id
                val isSaved = savedApplicationRepository.savedApplications().any { it.applicationUid == currentId }
                _uiState.update { it.copy(isSaved = isSaved) }
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                // Best-effort — a failed saved-state check leaves the toggle at its last-known state.
            }
        }
    }

    /**
     * Optimistically flips [ApplicationDetailUiState.isSaved], reverting and
     * surfacing an error on failure. Fires [onSaved] only on a successful
     * false-to-true save, never on unsave or failure.
     */
    public fun toggleSave() {
        val id = _uiState.value.application.id
        val wasSaved = _uiState.value.isSaved
        _uiState.update { it.copy(isSaved = !wasSaved, error = null) }
        viewModelScope.launch {
            try {
                if (wasSaved) {
                    savedApplicationRepository.unsave(id)
                } else {
                    savedApplicationRepository.save(id)
                    onSaved()
                }
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                _uiState.update { it.copy(isSaved = wasSaved, error = e) }
            }
        }
    }
}
