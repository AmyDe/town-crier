package uk.towncrierapp.data.webhooks

import kotlinx.coroutines.test.runTest
import kotlinx.serialization.json.Json
import okhttp3.Request
import okio.Buffer
import org.junit.jupiter.api.Test
import uk.towncrierapp.data.api.ApiClient
import uk.towncrierapp.data.api.FakeHttpTransport
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.webhooks.SigningSecret
import uk.towncrierapp.domain.webhooks.Webhook
import uk.towncrierapp.domain.webhooks.WebhookDisabledReason
import uk.towncrierapp.domain.webhooks.WebhookFailureReason
import uk.towncrierapp.domain.webhooks.WebhookFormat
import uk.towncrierapp.domain.webhooks.WebhookStatus
import uk.towncrierapp.domain.webhooks.WebhookTestResult
import java.time.Instant
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertNull

private const val SECRET = "tcwh_0123456789012345678901234567890123456789012"

private fun webhookJson(
    format: String = "json",
    status: String = "active",
    disabledReason: String = "null",
    createdAt: String = "2026-12-01T09:00:00Z",
    lastSuccessAt: String = "null",
    lastFailureReason: String = "null",
    secret: String? = null,
): String {
    val secretField = secret?.let { ""","secret":"$it"""" }.orEmpty()
    return """{"url":"https://example.org/hook","format":"$format","status":"$status",""" +
        """"disabledReason":$disabledReason,"paused":false,"createdAt":"$createdAt",""" +
        """"lastSuccessAt":$lastSuccessAt,"lastFailureAt":null,"lastFailureReason":$lastFailureReason,""" +
        """"lastFailureStatus":null$secretField}"""
}

class ApiWebhookRepositoryTest {
    private val transport = FakeHttpTransport()
    private val repository =
        ApiWebhookRepository(ApiClient("https://api-dev.towncrierapp.uk", transport, FakeAuthenticationService()))

    @Test
    fun `fetch maps every field of the response`() =
        runTest {
            transport.enqueueResponse(
                200,
                """{"url":"https://example.org/hook","format":"slack","status":"disabled",""" +
                    """"disabledReason":"gone","paused":true,"createdAt":"2026-12-01T09:00:00Z",""" +
                    """"lastSuccessAt":"2026-12-02T10:00:00Z","lastFailureAt":"2026-12-03T11:00:00Z",""" +
                    """"lastFailureReason":"http_status","lastFailureStatus":500}""",
            )

            val webhook = repository.fetch()

            assertEquals(
                Webhook(
                    url = "https://example.org/hook",
                    format = WebhookFormat.SLACK,
                    status = WebhookStatus.DISABLED,
                    disabledReason = WebhookDisabledReason.GONE,
                    isPaused = true,
                    createdAt = Instant.parse("2026-12-01T09:00:00Z"),
                    lastSuccessAt = Instant.parse("2026-12-02T10:00:00Z"),
                    lastFailureAt = Instant.parse("2026-12-03T11:00:00Z"),
                    lastFailureReason = WebhookFailureReason.HTTP_STATUS,
                    lastFailureStatus = 500,
                ),
                webhook,
            )
            assertRequest("GET", "/v1/me/webhook", body = "")
        }

    @Test
    fun `an unknown format, reasons and unreadable optional dates decode to nothing`() =
        runTest {
            transport.enqueueResponse(
                200,
                webhookJson(
                    format = "teams",
                    disabledReason = "\"new\"",
                    lastSuccessAt = "\"yesterday\"",
                    lastFailureReason = "\"new\"",
                ),
            )

            val webhook = checkNotNull(repository.fetch())

            assertNull(webhook.format)
            assertNull(webhook.disabledReason)
            assertNull(webhook.lastFailureReason)
            assertNull(webhook.lastSuccessAt)
        }

    @Test
    fun `an unknown status or an unreadable creation date fails the load`() =
        runTest {
            transport.enqueueResponse(200, webhookJson(status = "sleeping"))
            transport.enqueueResponse(200, webhookJson(createdAt = "never"))

            assertFailsWith<DomainError.Unexpected> { repository.fetch() }
            assertFailsWith<DomainError.Unexpected> { repository.fetch() }
        }

    @Test
    fun `fetch returns nothing when the account has no webhook`() =
        runTest {
            transport.enqueueResponse(404, """{"error":"webhook_not_found","message":"none"}""")

            assertNull(repository.fetch())
        }

    @Test
    fun `save sends url and format and returns the secret of a create`() =
        runTest {
            transport.enqueueResponse(201, webhookJson(format = "discord", secret = SECRET))

            val result = repository.save("https://example.org/hook", WebhookFormat.DISCORD)

            assertEquals(SigningSecret(SECRET), result.secret)
            assertEquals(WebhookFormat.DISCORD, result.webhook.format)
            assertRequest("PUT", "/v1/me/webhook", """{"url":"https://example.org/hook","format":"discord"}""")
        }

    @Test
    fun `save returns no secret for a replace`() =
        runTest {
            transport.enqueueResponse(200, webhookJson())

            assertNull(repository.save("https://example.org/hook", WebhookFormat.JSON).secret)
        }

    @Test
    fun `save reports a rejected address`() =
        runTest {
            transport.enqueueResponse(400, """{"error":"webhook_url_invalid","message":"no"}""")

            assertFailsWith<DomainError.WebhookUrlInvalid> { repository.save("http://x", WebhookFormat.JSON) }
        }

    @Test
    fun `an unreadable response never puts the secret into the error`() =
        runTest {
            transport.enqueueResponse(201, """{"secret":"$SECRET" broken""")
            transport.enqueueResponse(200, """{"secret":"$SECRET" broken""")

            val saved = assertFailsWith<DomainError.Unexpected> { repository.save("https://x", WebhookFormat.JSON) }
            val rotated = assertFailsWith<DomainError.Unexpected> { repository.rotateSecret() }

            listOf(saved, rotated).forEach { assertFalse(SECRET in it.stackTraceToString()) }
        }

    @Test
    fun `no printed form of a save result holds the secret`() =
        runTest {
            transport.enqueueResponse(201, webhookJson(secret = SECRET))

            val result = repository.save("https://example.org/hook", WebhookFormat.JSON)

            assertFalse(SECRET in result.toString())
        }

    @Test
    fun `remove sends a delete with no body`() =
        runTest {
            transport.enqueueResponse(204)

            repository.remove()

            assertRequest("DELETE", "/v1/me/webhook", body = "")
        }

    @Test
    fun `rotating returns the new secret`() =
        runTest {
            transport.enqueueResponse(200, """{"secret":"$SECRET"}""")

            assertEquals(SigningSecret(SECRET), repository.rotateSecret())
            assertRequest("POST", "/v1/me/webhook/secret", body = "")
        }

    @Test
    fun `a test event reports whether it was delivered and why not`() =
        runTest {
            transport.enqueueResponse(200, """{"delivered":true,"status":200,"failureReason":null}""")
            transport.enqueueResponse(200, """{"delivered":false,"status":null,"failureReason":"timeout"}""")

            assertEquals(WebhookTestResult(true, 200, null), repository.sendTest())
            assertRequest("POST", "/v1/me/webhook/test", body = "")
            assertEquals(WebhookTestResult(false, null, WebhookFailureReason.TIMEOUT), repository.sendTest())
        }

    @Test
    fun `rotating or testing a webhook that has gone says so`() =
        runTest {
            transport.enqueueResponse(404)
            transport.enqueueResponse(404, """{"error":"webhook_not_found","message":"none"}""")

            assertFailsWith<DomainError.WebhookNotFound> { repository.rotateSecret() }
            assertFailsWith<DomainError.WebhookNotFound> { repository.sendTest() }
        }

    private fun assertRequest(
        method: String,
        path: String,
        body: String,
    ) {
        val request: Request = transport.requests.last()
        assertEquals(method, request.method)
        assertEquals(path, request.url.encodedPath)
        val sent = Buffer().also { request.body?.writeTo(it) }.readUtf8()
        if (body.isEmpty()) {
            assertEquals("", sent)
        } else {
            assertEquals(Json.parseToJsonElement(body), Json.parseToJsonElement(sent))
        }
    }
}
