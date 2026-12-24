package uk.towncrierapp.presentation.features.webhooks

import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.update

public class SecretControls internal constructor(
    private val state: MutableStateFlow<WebhookUiState>,
    private val clipboard: SensitiveClipboard,
) {
    public fun reveal() {
        state.update { it.copy(isSecretExpanded = it.secret != null) }
    }

    public fun copy() {
        state.value.secret?.let(clipboard::copy)
    }
}
