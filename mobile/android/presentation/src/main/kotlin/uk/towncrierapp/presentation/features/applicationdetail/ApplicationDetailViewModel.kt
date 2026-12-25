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
import uk.towncrierapp.domain.anonymous.PublicApplicationRepository
import uk.towncrierapp.domain.applications.PlanningApplication
import uk.towncrierapp.domain.applications.PlanningApplicationRepository
import uk.towncrierapp.domain.applications.SavedApplicationRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.presentation.sharing.ShareLinkCode
import uk.towncrierapp.presentation.sharing.ShareUrl

/**
 * Drives the application detail screen: [initial] renders instantly and [refresh] replaces it. Without a saved
 * repository there is no Save, which is how a signed-out user sees it. With `isCurrent`, [initial] was read for
 * this open, so the first [refresh] does nothing.
 */
@Suppress("LongParameterList") // Every parameter is a collaborator, or has a default.
public class ApplicationDetailViewModel private constructor(
    initial: PlanningApplication,
    private val fetch: suspend (PlanningApplication) -> PlanningApplication?,
    private val savedApplicationRepository: SavedApplicationRepository?,
    private val onSaved: suspend () -> Unit,
    private val onPortalOpened: suspend () -> Unit,
    private val newLinkCode: () -> String,
    private var isCurrent: Boolean,
) : ViewModel() {
    @Suppress("LongParameterList")
    public constructor(
        repository: PlanningApplicationRepository,
        savedApplicationRepository: SavedApplicationRepository,
        initial: PlanningApplication,
        onSaved: suspend () -> Unit = {},
        onPortalOpened: suspend () -> Unit = {},
        newLinkCode: () -> String = ShareLinkCode::generate,
        isCurrent: Boolean = false,
    ) : this(
        initial = initial,
        fetch = { repository.detail(it.id.authority, it.id.name) },
        savedApplicationRepository = savedApplicationRepository,
        onSaved = onSaved,
        onPortalOpened = onPortalOpened,
        newLinkCode = newLinkCode,
        isCurrent = isCurrent,
    )

    private val _uiState =
        MutableStateFlow(
            ApplicationDetailUiState(
                application = initial,
                authoritySlug = initial.authority.slug,
                canSave = savedApplicationRepository != null,
            ),
        )
    public val uiState: StateFlow<ApplicationDetailUiState> = _uiState.asStateFlow()

    private var refreshJob: Job? = null

    /** Opens the council's portal through [open], and reports it only if something showed the page. */
    public fun openPortal(
        url: String,
        open: (String) -> Boolean,
    ) {
        if (open(url)) viewModelScope.launch { onPortalOpened() }
    }

    /** The link for one share, carrying a new code each time; `null` until the authority slug is known. */
    public fun makeShareLink(): String? {
        val state = _uiState.value
        val slug = state.authoritySlug ?: return null
        return ShareUrl.build(slug, state.application.id.name, newLinkCode())
    }

    /** Refreshes in the background, keeping what is shown if that fails. A second call while one is already in flight is ignored, not queued or restarted. */
    @Suppress("SwallowedException") // The cached application stays on screen.
    public fun refresh() {
        if (isCurrent) {
            isCurrent = false
            return
        }
        if (refreshJob?.isActive == true) return
        refreshJob =
            viewModelScope.launch {
                _uiState.update { it.copy(isRefreshing = true, error = null) }
                try {
                    val fresh = fetch(_uiState.value.application)
                    _uiState.update {
                        it.copy(
                            application = fresh ?: it.application,
                            authoritySlug = fresh?.authority?.slug ?: it.authoritySlug,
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
        val savedApplicationRepository = savedApplicationRepository ?: return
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
        val savedApplicationRepository = savedApplicationRepository ?: return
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

    public companion object {
        /** The signed-out screen: no Save, and a refresh by slug when the application has one. */
        public fun anonymous(
            repository: PublicApplicationRepository,
            initial: PlanningApplication,
            onPortalOpened: suspend () -> Unit = {},
            newLinkCode: () -> String = ShareLinkCode::generate,
            isCurrent: Boolean = false,
        ): ApplicationDetailViewModel =
            ApplicationDetailViewModel(
                initial = initial,
                fetch = { shown -> shown.authority.slug?.let { repository.bySlug(it, shown.id.name) } },
                savedApplicationRepository = null,
                onSaved = {},
                onPortalOpened = onPortalOpened,
                newLinkCode = newLinkCode,
                isCurrent = isCurrent,
            )
    }
}
