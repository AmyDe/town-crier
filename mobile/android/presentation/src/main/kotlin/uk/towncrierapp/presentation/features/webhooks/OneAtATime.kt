package uk.towncrierapp.presentation.features.webhooks

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import uk.towncrierapp.domain.auth.DomainError

/**
 * Runs the webhook operations. A call made while one runs is ignored, and a failure is shown inline.
 * [onGone] runs first when the server no longer has the webhook.
 */
internal class OneAtATime(
    private val state: MutableStateFlow<WebhookUiState>,
    private val scope: CoroutineScope,
    private val onGone: () -> Unit,
) {
    fun run(
        operation: WebhookOperation,
        block: suspend () -> Unit,
    ) {
        if (state.value.isBusy) return
        state.update { it.copy(isBusy = true, problem = null, testResult = null) }
        scope.launch {
            try {
                block()
            } catch (e: DomainError) {
                if (e == DomainError.WebhookNotFound) onGone()
                state.update {
                    it.copy(problem = WebhookProblem(e, operation), failureCount = it.failureCount + 1)
                }
            } finally {
                state.update { it.copy(isBusy = false) }
            }
        }
    }
}
