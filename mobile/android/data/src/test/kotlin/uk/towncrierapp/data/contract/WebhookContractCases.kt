package uk.towncrierapp.data.contract

import uk.towncrierapp.data.webhooks.ApiWebhookRepository
import uk.towncrierapp.data.webhooks.WebhookDto
import uk.towncrierapp.data.webhooks.WebhookSecretDto
import uk.towncrierapp.data.webhooks.WebhookTestResultDto
import uk.towncrierapp.domain.webhooks.SigningSecret
import uk.towncrierapp.domain.webhooks.Webhook
import uk.towncrierapp.domain.webhooks.WebhookDisabledReason
import uk.towncrierapp.domain.webhooks.WebhookFailureReason
import uk.towncrierapp.domain.webhooks.WebhookFormat
import uk.towncrierapp.domain.webhooks.WebhookSaveResult
import uk.towncrierapp.domain.webhooks.WebhookStatus
import uk.towncrierapp.domain.webhooks.WebhookTestResult
import java.time.Instant
import kotlin.test.assertEquals

private const val WEBHOOK_PATH = "/v1/me/webhook"
private const val HOOK_URL = "https://hooks.example.org/town-crier"
private val fakeSecret = SigningSecret("tcwh_contract-fake-secret-not-a-real-value00")

private val storedWebhook =
    Webhook(
        url = HOOK_URL,
        format = WebhookFormat.SLACK,
        status = WebhookStatus.DISABLED,
        disabledReason = WebhookDisabledReason.FAILURES,
        isPaused = false,
        createdAt = Instant.parse("2026-05-01T09:00:00Z"),
        lastSuccessAt = Instant.parse("2026-05-02T10:15:30Z"),
        lastFailureAt = Instant.parse("2026-05-03T10:15:30Z"),
        lastFailureReason = WebhookFailureReason.HTTP_STATUS,
        lastFailureStatus = 502,
    )

private val createdWebhook =
    storedWebhook.copy(
        format = WebhookFormat.JSON,
        status = WebhookStatus.ACTIVE,
        disabledReason = null,
        lastSuccessAt = null,
        lastFailureAt = null,
        lastFailureReason = null,
        lastFailureStatus = null,
    )

private val replacedWebhook =
    storedWebhook.copy(
        url = "$HOOK_URL-2",
        format = WebhookFormat.DISCORD,
        status = WebhookStatus.ACTIVE,
        disabledReason = null,
    )

private fun saveCase(
    expected: Webhook,
    secret: SigningSecret?,
) = ContractCase(
    path = WEBHOOK_PATH,
    responseDescriptor = WebhookDto.serializer().descriptor,
) { client ->
    val result = ApiWebhookRepository(client).save(expected.url, checkNotNull(expected.format))

    assertEquals(WebhookSaveResult(expected, secret), result)
}

internal val webhookContractCases: Map<String, ContractCase> =
    mapOf(
        "webhook-get" to
            ContractCase(
                path = WEBHOOK_PATH,
                responseDescriptor = WebhookDto.serializer().descriptor,
            ) { client ->
                assertEquals(storedWebhook, ApiWebhookRepository(client).fetch())
            },
        "webhook-create" to saveCase(createdWebhook, fakeSecret),
        "webhook-replace" to saveCase(replacedWebhook, secret = null),
        "webhook-delete" to
            ContractCase(path = WEBHOOK_PATH) { client -> ApiWebhookRepository(client).remove() },
        "webhook-secret" to
            ContractCase(
                path = "$WEBHOOK_PATH/secret",
                responseDescriptor = WebhookSecretDto.serializer().descriptor,
            ) { client ->
                assertEquals(fakeSecret, ApiWebhookRepository(client).rotateSecret())
            },
        "webhook-test" to
            ContractCase(
                path = "$WEBHOOK_PATH/test",
                responseDescriptor = WebhookTestResultDto.serializer().descriptor,
            ) { client ->
                assertEquals(
                    WebhookTestResult(false, 500, WebhookFailureReason.HTTP_STATUS),
                    ApiWebhookRepository(client).sendTest(),
                )
            },
    )
