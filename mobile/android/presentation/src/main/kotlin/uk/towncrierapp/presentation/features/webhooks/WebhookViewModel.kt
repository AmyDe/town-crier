package uk.towncrierapp.presentation.features.webhooks

import androidx.lifecycle.ViewModel
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.asStateFlow
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.webhooks.WebhookFormat
import uk.towncrierapp.domain.webhooks.WebhookRepository

public class WebhookViewModel(
    private val repository: WebhookRepository,
    private val clipboard: SensitiveClipboard,
    private val tier: StateFlow<SubscriptionTier>,
) : ViewModel() {
    private val _uiState = MutableStateFlow(WebhookUiState())
    public val uiState: StateFlow<WebhookUiState> = _uiState.asStateFlow()

    public fun load() {}

    public fun setUrl(url: String) {}

    public fun setFormat(format: WebhookFormat) {}

    public fun save() {}

    public fun sendTest() {}

    public fun rotateSecret() {}

    public fun requestRemove() {}

    public fun cancelRemove() {}

    public fun confirmRemove() {}

    public fun revealSecret() {}

    public fun copySecret() {}

    public fun reset() {}
}
