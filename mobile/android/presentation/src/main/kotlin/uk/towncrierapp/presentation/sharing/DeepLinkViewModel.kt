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
import uk.towncrierapp.domain.applications.PlanningApplicationRepository
import uk.towncrierapp.domain.auth.DomainError

/**
 * Resolves a parsed [DeepLink] into a [DeepLinkResolution] the NavHost layer
 * acts on.
 *
 * [onOpenedAlert] fires the review-prompt `openedAlert` signal only for the
 * by-id path (push taps and `/applications/{uid}` App Links). A public share
 * link deliberately omits it: arriving from a shared web link is not the
 * instant-alert payoff.
 */
public class DeepLinkViewModel(
    private val repository: PlanningApplicationRepository,
    private val onOpenedAlert: suspend () -> Unit = {},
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
                        resolveApplicationDetail(deepLink)
                    }

                    is DeepLink.ShareApplication -> {
                        resolveShareApplication(deepLink)
                    }
                }
            }
    }

    private suspend fun resolveApplicationDetail(deepLink: DeepLink.ApplicationDetail) {
        try {
            val application = repository.detail(deepLink.id.authority, deepLink.id.name)
            _uiState.update {
                it.copy(isResolving = false, resolution = DeepLinkResolution.ShowApplication(application))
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
