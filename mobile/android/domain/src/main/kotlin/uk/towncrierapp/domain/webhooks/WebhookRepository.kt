package uk.towncrierapp.domain.webhooks

/** The account's one webhook. Every method throws [uk.towncrierapp.domain.auth.DomainError] on failure. */
public interface WebhookRepository {
    /** `null` when the account has no webhook. */
    public suspend fun fetch(): Webhook?

    /** Creates or replaces the webhook. A replace also switches a switched-off webhook on again. */
    public suspend fun save(
        url: String,
        format: WebhookFormat,
    ): WebhookSaveResult

    public suspend fun remove()

    public suspend fun rotateSecret(): SigningSecret

    public suspend fun sendTest(): WebhookTestResult
}
