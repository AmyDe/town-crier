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
    clipboard: SensitiveClipboard,
    private val tier: StateFlow<SubscriptionTier>,
) : ViewModel() {
    private val _uiState = MutableStateFlow(WebhookUiState())
    public val uiState: StateFlow<WebhookUiState> = _uiState.asStateFlow()

    /** What can be done with a secret that is on screen. */
    public val secretControls: SecretControls = SecretControls(_uiState, clipboard)

    private val operations =
        OneAtATime(_uiState, viewModelScope, onGone = { _uiState.showNoWebhook(tier.value) })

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
        operations.run(WebhookOperation.SAVE) {
            val result = repository.save(state.url.trim(), format)
            _uiState.show(result.webhook)
            _uiState.storeSecret(result.secret)
        }
    }

    public fun sendTest() {
        operations.run(WebhookOperation.TEST) {
            val result = repository.sendTest()
            _uiState.update { it.copy(testResult = result) }
        }
    }

    public fun rotateSecret() {
        operations.run(WebhookOperation.ROTATE) { _uiState.storeSecret(repository.rotateSecret()) }
    }

    /** Shows or dismisses the question that [confirmRemove] answers. */
    public fun askToRemove(isAsking: Boolean) {
        _uiState.update { it.copy(isConfirmingRemove = isAsking) }
    }

    public fun confirmRemove() {
        askToRemove(false)
        operations.run(WebhookOperation.REMOVE) {
            repository.remove()
            _uiState.showNoWebhook(tier.value)
        }
    }

    /** Forgets everything that must not outlive the screen. */
    public fun reset() {
        _uiState.forgetSecretAndResult()
    }

    private fun startLoad() {
        _uiState.update { it.copy(content = WebhookContent.Loading, problem = null) }
        loadJob =
            viewModelScope.launch {
                try {
                    val webhook = repository.fetch()
                    if (webhook == null) _uiState.showNoWebhook(tier.value) else _uiState.show(webhook)
                } catch (e: DomainError) {
                    val problem =
                        WebhookProblem(e, WebhookOperation.LOAD).takeIf {
                            e == DomainError.SessionExpired || e == DomainError.NetworkUnavailable
                        }
                    _uiState.update {
                        it.copy(
                            content = WebhookContent.LoadFailed,
                            problem = problem,
                            failureCount = it.failureCount + 1,
                        )
                    }
                }
            }
    }
}

private fun MutableStateFlow<WebhookUiState>.showNoWebhook(tier: SubscriptionTier) {
    val content = if (tier == SubscriptionTier.PRO) WebhookContent.Empty else WebhookContent.Upsell
    update { it.copy(content = content, url = "", format = WebhookFormat.JSON) }
    forgetSecretAndResult()
}

private fun MutableStateFlow<WebhookUiState>.show(webhook: Webhook) {
    update { it.copy(content = WebhookContent.Configured(webhook), url = webhook.url, format = webhook.format) }
}

private fun MutableStateFlow<WebhookUiState>.storeSecret(secret: SigningSecret?) {
    update { it.copy(secret = secret, isSecretExpanded = false) }
}

private fun MutableStateFlow<WebhookUiState>.forgetSecretAndResult() {
    storeSecret(null)
    update { it.copy(testResult = null, isConfirmingRemove = false) }
}
