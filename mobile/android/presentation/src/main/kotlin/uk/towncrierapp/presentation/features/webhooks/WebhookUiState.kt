package uk.towncrierapp.presentation.features.webhooks

import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.webhooks.SigningSecret
import uk.towncrierapp.domain.webhooks.Webhook
import uk.towncrierapp.domain.webhooks.WebhookFormat
import uk.towncrierapp.domain.webhooks.WebhookTestResult

public sealed interface WebhookContent {
    public data object Loading : WebhookContent

    public data object LoadFailed : WebhookContent

    /** No webhook, and the account is not on Pro. */
    public data object Upsell : WebhookContent

    /** No webhook yet, on Pro. */
    public data object Empty : WebhookContent

    public data class Configured(
        public val webhook: Webhook,
    ) : WebhookContent
}

public enum class WebhookOperation { LOAD, SAVE, TEST, ROTATE, REMOVE }

/** A failure shown inline, beside what is on screen. */
public data class WebhookProblem(
    public val error: DomainError,
    public val operation: WebhookOperation,
)

public data class WebhookUiState(
    val content: WebhookContent = WebhookContent.Loading,
    val url: String = "",
    /** `null` when the server's format is one this build does not know. */
    val format: WebhookFormat? = WebhookFormat.JSON,
    val secret: SigningSecret? = null,
    val isSecretExpanded: Boolean = false,
    val testResult: WebhookTestResult? = null,
    val problem: WebhookProblem? = null,
    val isBusy: Boolean = false,
    val isConfirmingRemove: Boolean = false,
) {
    public val canSave: Boolean get() = !isBusy && url.isNotBlank() && format != null

    /** Slack and Discord never read the signing header, so their secret waits behind a button. */
    public val showsSecret: Boolean
        get() =
            secret != null &&
                (isSecretExpanded || (format != WebhookFormat.SLACK && format != WebhookFormat.DISCORD))
}
