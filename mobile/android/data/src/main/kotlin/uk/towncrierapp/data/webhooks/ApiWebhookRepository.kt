package uk.towncrierapp.data.webhooks

import kotlinx.serialization.KSerializer
import kotlinx.serialization.Serializable
import kotlinx.serialization.json.Json
import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.data.api.ApiEndpoint
import uk.towncrierapp.data.api.DotNetTimeParser
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.webhooks.SigningSecret
import uk.towncrierapp.domain.webhooks.Webhook
import uk.towncrierapp.domain.webhooks.WebhookDisabledReason
import uk.towncrierapp.domain.webhooks.WebhookFailureReason
import uk.towncrierapp.domain.webhooks.WebhookFormat
import uk.towncrierapp.domain.webhooks.WebhookRepository
import uk.towncrierapp.domain.webhooks.WebhookSaveResult
import uk.towncrierapp.domain.webhooks.WebhookStatus
import uk.towncrierapp.domain.webhooks.WebhookTestResult

private const val PATH = "/v1/me/webhook"

private val json = Json { ignoreUnknownKeys = true }

/** `WebhookRepository` over `/v1/me/webhook`. */
public class ApiWebhookRepository(
    private val apiClient: ApiClient,
) : WebhookRepository {
    @Suppress("SwallowedException") // A 404 means the account has no webhook.
    override suspend fun fetch(): Webhook? =
        try {
            read(ApiEndpoint.get(PATH), WebhookDto.serializer()).toDomain()
        } catch (e: DomainError.WebhookNotFound) {
            null
        } catch (e: DomainError.NotFound) {
            null
        }

    override suspend fun save(
        url: String,
        format: WebhookFormat,
    ): WebhookSaveResult {
        val body = json.encodeToString(SaveWebhookDto.serializer(), SaveWebhookDto(url, format.wireValue))
        val dto = read(ApiEndpoint.put(PATH, body = body), WebhookDto.serializer())
        return WebhookSaveResult(dto.toDomain(), dto.secret?.let(::SigningSecret))
    }

    override suspend fun remove() {
        apiClient.requestBytes(ApiEndpoint.delete(PATH))
    }

    override suspend fun rotateSecret(): SigningSecret =
        missingAsGone { SigningSecret(read(ApiEndpoint.post("$PATH/secret"), WebhookSecretDto.serializer()).secret) }

    override suspend fun sendTest(): WebhookTestResult =
        missingAsGone { read(ApiEndpoint.post("$PATH/test"), WebhookTestResultDto.serializer()).toDomain() }

    // Not ApiClient.request: its decoding error quotes the response body, which can hold the signing secret.
    @Suppress("SwallowedException")
    private suspend fun <T> read(
        endpoint: ApiEndpoint,
        serializer: KSerializer<T>,
    ): T {
        val bytes = apiClient.requestBytes(endpoint)
        return try {
            json.decodeFromString(serializer, bytes.decodeToString())
        } catch (e: IllegalArgumentException) {
            throw unrecognised()
        }
    }

    @Suppress("SwallowedException")
    private suspend fun <T> missingAsGone(block: suspend () -> T): T =
        try {
            block()
        } catch (e: DomainError.NotFound) {
            throw DomainError.WebhookNotFound
        }
}

private fun unrecognised(): DomainError = DomainError.Unexpected("Unrecognised webhook response")

@Serializable
internal class SaveWebhookDto(
    val url: String,
    val format: String,
)

@Serializable
internal data class WebhookDto(
    val url: String,
    val format: String,
    val status: String,
    val disabledReason: String? = null,
    val paused: Boolean,
    val createdAt: String,
    val lastSuccessAt: String? = null,
    val lastFailureAt: String? = null,
    val lastFailureReason: String? = null,
    val lastFailureStatus: Int? = null,
    val secret: String? = null,
) {
    // The generated form would print the signing secret.
    override fun toString(): String = "WebhookDto(redacted)"
}

@Serializable
internal class WebhookSecretDto(
    val secret: String,
)

@Serializable
internal class WebhookTestResultDto(
    val delivered: Boolean,
    val status: Int? = null,
    val failureReason: String? = null,
)

private fun WebhookDto.toDomain(): Webhook =
    Webhook(
        url = url,
        format = WebhookFormat.fromWireValue(format),
        status = WebhookStatus.fromWireValue(status) ?: throw unrecognised(),
        disabledReason = disabledReason?.let(WebhookDisabledReason::fromWireValue),
        isPaused = paused,
        createdAt = DotNetTimeParser.parse(createdAt)?.toInstant() ?: throw unrecognised(),
        lastSuccessAt = lastSuccessAt?.let(DotNetTimeParser::parse)?.toInstant(),
        lastFailureAt = lastFailureAt?.let(DotNetTimeParser::parse)?.toInstant(),
        lastFailureReason = lastFailureReason?.let(WebhookFailureReason::fromWireValue),
        lastFailureStatus = lastFailureStatus,
    )

private fun WebhookTestResultDto.toDomain(): WebhookTestResult =
    WebhookTestResult(delivered, status, failureReason?.let(WebhookFailureReason::fromWireValue))
