package uk.towncrierapp.presentation.features.webhooks

import androidx.lifecycle.ViewModel
import androidx.lifecycle.viewModelScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import kotlinx.coroutines.flow.drop
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.webhooks.SigningSecret
import uk.towncrierapp.domain.webhooks.Webhook
import uk.towncrierapp.domain.webhooks.WebhookFormat
import uk.towncrierapp.domain.webhooks.WebhookRepository

/**
 * Loads, saves, tests, rotates and removes the account's webhook. The signing secret is held only here: call
 * [reset] when the screen is left. A change of [tier] reads the webhook again.
 */
public class WebhookViewModel(
    private val repository: WebhookRepository,
    private val clipboard: SensitiveClipboard,
    private val tier: StateFlow<SubscriptionTier>,
) : ViewModel() {
    private val _uiState = MutableStateFlow(WebhookUiState())
    public val uiState: StateFlow<WebhookUiState> = _uiState.asStateFlow()

    private var loadJob: Job? = null

    init {
        viewModelScope.launch {
            tier.drop(1).collect {
                reset()
                loadJob?.cancel()
                startLoad()
            }
        }
    }

    public fun load() {
        if (loadJob?.isActive == true || _uiState.value.isBusy) return
        startLoad()
    }

    public fun setUrl(url: String) {
        _uiState.update { it.copy(url = url) }
    }

    public fun setFormat(format: WebhookFormat) {
        _uiState.update { it.copy(format = format) }
    }

    public fun save() {
        val state = _uiState.value
        val format = state.format
        if (!state.canSave || format == null) return
        perform(WebhookOperation.SAVE) {
            val result = repository.save(state.url.trim(), format)
            show(result.webhook)
            storeSecret(result.secret)
        }
    }

    public fun sendTest() {
        perform(WebhookOperation.TEST) {
            val result = repository.sendTest()
            _uiState.update { it.copy(testResult = result) }
        }
    }

    public fun rotateSecret() {
        perform(WebhookOperation.ROTATE) { storeSecret(repository.rotateSecret()) }
    }

    public fun requestRemove() {
        _uiState.update { it.copy(isConfirmingRemove = true) }
    }

    public fun cancelRemove() {
        _uiState.update { it.copy(isConfirmingRemove = false) }
    }

    public fun confirmRemove() {
        cancelRemove()
        perform(WebhookOperation.REMOVE) {
            repository.remove()
            showNoWebhook()
        }
    }

    public fun revealSecret() {
        _uiState.update { it.copy(isSecretExpanded = it.secret != null) }
    }

    public fun copySecret() {
        _uiState.value.secret?.let(clipboard::copy)
    }

    /** Forgets everything that must not outlive the screen. */
    public fun reset() {
        storeSecret(null)
        _uiState.update { it.copy(testResult = null, isConfirmingRemove = false) }
    }

    private fun startLoad() {
        _uiState.update { it.copy(content = WebhookContent.Loading, problem = null) }
        loadJob =
            viewModelScope.launch {
                try {
                    val webhook = repository.fetch()
                    if (webhook == null) showNoWebhook() else show(webhook)
                } catch (e: DomainError) {
                    val problem =
                        WebhookProblem(e, WebhookOperation.LOAD).takeIf {
                            e == DomainError.SessionExpired || e == DomainError.NetworkUnavailable
                        }
                    _uiState.update { it.copy(content = WebhookContent.LoadFailed, problem = problem) }
                }
            }
    }

    private fun perform(
        operation: WebhookOperation,
        block: suspend () -> Unit,
    ) {
        if (_uiState.value.isBusy) return
        _uiState.update { it.copy(isBusy = true, problem = null, testResult = null) }
        viewModelScope.launch {
            try {
                block()
            } catch (e: DomainError) {
                if (e == DomainError.WebhookNotFound) showNoWebhook()
                _uiState.update { it.copy(problem = WebhookProblem(e, operation)) }
            } finally {
                _uiState.update { it.copy(isBusy = false) }
            }
        }
    }

    private fun show(webhook: Webhook) {
        _uiState.update {
            it.copy(content = WebhookContent.Configured(webhook), url = webhook.url, format = webhook.format)
        }
    }

    private fun showNoWebhook() {
        val content = if (tier.value == SubscriptionTier.PRO) WebhookContent.Empty else WebhookContent.Upsell
        _uiState.update { it.copy(content = content, url = "", format = WebhookFormat.JSON) }
        reset()
    }

    private fun storeSecret(secret: SigningSecret?) {
        _uiState.update { it.copy(secret = secret, isSecretExpanded = false) }
    }
}
