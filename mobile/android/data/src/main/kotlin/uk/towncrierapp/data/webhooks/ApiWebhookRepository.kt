package uk.towncrierapp.data.webhooks

import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.domain.webhooks.SigningSecret
import uk.towncrierapp.domain.webhooks.Webhook
import uk.towncrierapp.domain.webhooks.WebhookFormat
import uk.towncrierapp.domain.webhooks.WebhookRepository
import uk.towncrierapp.domain.webhooks.WebhookSaveResult
import uk.towncrierapp.domain.webhooks.WebhookTestResult

/** `WebhookRepository` over `/v1/me/webhook`. */
public class ApiWebhookRepository(
    private val apiClient: ApiClient,
) : WebhookRepository {
    override suspend fun fetch(): Webhook? = TODO()

    override suspend fun save(
        url: String,
        format: WebhookFormat,
    ): WebhookSaveResult = TODO()

    override suspend fun remove(): Unit = TODO()

    override suspend fun rotateSecret(): SigningSecret = TODO()

    override suspend fun sendTest(): WebhookTestResult = TODO()
}
