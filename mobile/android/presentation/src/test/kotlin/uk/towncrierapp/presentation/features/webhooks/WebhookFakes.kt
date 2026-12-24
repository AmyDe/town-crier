package uk.towncrierapp.presentation.features.webhooks

import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.flow.MutableStateFlow
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.subscriptions.SubscriptionTier
import uk.towncrierapp.domain.webhooks.SigningSecret
import uk.towncrierapp.domain.webhooks.Webhook
import uk.towncrierapp.domain.webhooks.WebhookDisabledReason
import uk.towncrierapp.domain.webhooks.WebhookFailureReason
import uk.towncrierapp.domain.webhooks.WebhookFormat
import uk.towncrierapp.domain.webhooks.WebhookRepository
import uk.towncrierapp.domain.webhooks.WebhookSaveResult
import uk.towncrierapp.domain.webhooks.WebhookStatus
import uk.towncrierapp.domain.webhooks.WebhookTestResult
import java.time.Instant

internal val aSecret = SigningSecret("tcwh_first")

internal fun aWebhook(
    url: String = "https://example.org/hook",
    format: WebhookFormat? = WebhookFormat.JSON,
    status: WebhookStatus = WebhookStatus.ACTIVE,
    disabledReason: WebhookDisabledReason? = null,
    isPaused: Boolean = false,
    lastFailureReason: WebhookFailureReason? = null,
): Webhook =
    Webhook(
        url = url,
        format = format,
        status = status,
        disabledReason = disabledReason,
        isPaused = isPaused,
        createdAt = Instant.parse("2026-12-01T09:00:00Z"),
        lastSuccessAt = null,
        lastFailureAt = null,
        lastFailureReason = lastFailureReason,
        lastFailureStatus = null,
    )

internal class FakeWebhookRepository : WebhookRepository {
    var stored: Webhook? = null
    var createdSecret: SigningSecret? = aSecret
    var rotatedSecret = SigningSecret("tcwh_rotated")
    var testResult = WebhookTestResult(delivered = true, status = 200, failureReason = null)

    var fetchFailure: DomainError? = null
    var operationFailure: DomainError? = null

    /** When set, the next operation waits for it. */
    var gate: CompletableDeferred<Unit>? = null

    val saveCalls = mutableListOf<Pair<String, WebhookFormat>>()
    var fetchCalls = 0
    var removeCalls = 0
    var rotateCalls = 0
    var testCalls = 0

    override suspend fun fetch(): Webhook? {
        fetchCalls++
        fetchFailure?.let { throw it }
        return stored
    }

    override suspend fun save(
        url: String,
        format: WebhookFormat,
    ): WebhookSaveResult {
        saveCalls += url to format
        answer()
        val secret = createdSecret.takeIf { stored == null }
        val webhook = aWebhook(url = url, format = format)
        stored = webhook
        return WebhookSaveResult(webhook, secret)
    }

    override suspend fun remove() {
        removeCalls++
        answer()
        stored = null
    }

    override suspend fun rotateSecret(): SigningSecret {
        rotateCalls++
        answer()
        return rotatedSecret
    }

    override suspend fun sendTest(): WebhookTestResult {
        testCalls++
        answer()
        return testResult
    }

    private suspend fun answer() {
        gate?.await()
        operationFailure?.let { throw it }
    }
}

internal class FakeSensitiveClipboard : SensitiveClipboard {
    val copied = mutableListOf<SigningSecret>()

    override fun copy(secret: SigningSecret) {
        copied += secret
    }
}

internal class WebhookHarness(
    tier: SubscriptionTier = SubscriptionTier.PRO,
    stored: Webhook? = null,
) {
    val repository = FakeWebhookRepository().also { it.stored = stored }
    val clipboard = FakeSensitiveClipboard()
    val tier = MutableStateFlow(tier)
    val viewModel = WebhookViewModel(repository, clipboard, this.tier)
    val state: WebhookUiState get() = viewModel.uiState.value

    fun loaded(): WebhookHarness = also { viewModel.load() }

    /** Loads with no webhook, then creates one, so that the secret is on screen. */
    fun created(format: WebhookFormat = WebhookFormat.JSON): WebhookHarness =
        loaded().also {
            viewModel.setUrl("https://example.org/hook")
            viewModel.setFormat(format)
            viewModel.save()
        }
}
