package uk.towncrierapp.presentation.sharing

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.applications.PlanningApplicationId
import uk.towncrierapp.domain.applications.PlanningApplicationRepository
import uk.towncrierapp.domain.auth.DomainError

/**
 * Resolves a parsed [DeepLink] into a [DeepLinkResolution] the NavHost layer
 * acts on.
 *
 * [onOpenedAlert] fires the review-prompt `openedAlert` signal only for the
 * by-id path (push taps and `/applications/{uid}` App Links). A public share
 * link deliberately omits it: arriving from a shared web link is not the
 * instant-alert payoff. [markRead] is for push taps only.
 */
public class DeepLinkViewModel(
    private val repository: PlanningApplicationRepository,
    private val onOpenedAlert: suspend () -> Unit = {},
    private val markRead: suspend (PlanningApplicationId) -> Unit = {},
) : ViewModel() {
    private val _uiState = MutableStateFlow(DeepLinkUiState())
    public val uiState: StateFlow<DeepLinkUiState> = _uiState.asStateFlow()

    private var resolveJob: Job? = null

    /** A newer link abandons one still loading. */
    public fun resolve(deepLink: DeepLink) {
        resolveJob?.cancel()
        resolveJob =
            viewModelScope.launch {
                _uiState.update { it.copy(isResolving = true, error = null) }
                when (deepLink) {
                    DeepLink.ApplicationsList -> {
                        _uiState.update {
                            it.copy(isResolving = false, resolution = DeepLinkResolution.ShowApplicationsList)
                        }
                    }

                    is DeepLink.ApplicationDetail -> {
                        resolveApplicationDetail(deepLink.id)
                    }

                    is DeepLink.Alert -> {
                        resolveApplicationDetail(deepLink.id)
                        markAlertRead(deepLink.id)
                    }

                    is DeepLink.ShareApplication -> {
                        resolveShareApplication(deepLink)
                    }
                }
            }
    }

    // Its own job, so that a newer link does not cancel it.
    @Suppress("SwallowedException") // Best-effort: the row stays unread.
    private fun markAlertRead(id: PlanningApplicationId) {
        viewModelScope.launch {
            try {
                markRead(id)
            } catch (e: CancellationException) {
                throw e
            } catch (e: DomainError) {
                // See above.
            }
        }
    }

    private suspend fun resolveApplicationDetail(id: PlanningApplicationId) {
        try {
            val application = repository.detail(id.authority, id.name)
            _uiState.update {
                it.copy(
                    isResolving = false,
                    resolution = DeepLinkResolution.ShowApplication(application, isCurrent = true),
                )
            }
            onOpenedAlert()
        } catch (e: CancellationException) {
            throw e
        } catch (e: DomainError) {
            _uiState.update { it.copy(isResolving = false, error = e) }
        }
    }

    private suspend fun resolveShareApplication(deepLink: DeepLink.ShareApplication) {
        try {
            val application = repository.detailBySlug(deepLink.authoritySlug, deepLink.ref)
            // Not current: only the detail's by-id read updates the user's saved snapshot on the server.
            _uiState.update {
                it.copy(isResolving = false, resolution = DeepLinkResolution.ShowApplication(application))
            }
        } catch (e: CancellationException) {
            throw e
        } catch (e: DomainError) {
            _uiState.update { it.copy(isResolving = false, error = e) }
        }
    }

    /** Clears [DeepLinkUiState.resolution] once the NavHost layer has acted on it — a one-shot effect (compose-ui.md). */
    public fun consumeResolution() {
        _uiState.update { it.copy(resolution = null) }
    }

    /** Clears [DeepLinkUiState.error] once the caller has surfaced it. */
    public fun consumeError() {
        _uiState.update { it.copy(error = null) }
    }
}
