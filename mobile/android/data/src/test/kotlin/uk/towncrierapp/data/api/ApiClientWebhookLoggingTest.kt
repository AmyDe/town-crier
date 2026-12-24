package uk.towncrierapp.data.api

import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import uk.towncrierapp.data.webhooks.ApiWebhookRepository
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import uk.towncrierapp.domain.webhooks.WebhookFormat
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith
import kotlin.test.assertFalse
import kotlin.test.assertTrue

private const val SECRET = "tcwh_0123456789012345678901234567890123456789012"
private const val HOOK = "https://hooks.example.org/T000/private-path"

class ApiClientWebhookLoggingTest {
    @Test
    fun `no request or response body of a webhook call reaches the log`() =
        runTest {
            val lines = mutableListOf<String>()
            val transport = FakeHttpTransport()
            val client =
                ApiClient(
                    baseUrl = "https://api-dev.towncrierapp.uk",
                    transport = transport,
                    authService = FakeAuthenticationService(),
                    enableDebugLogging = true,
                    logLine = { lines += it },
                )
            val repository = ApiWebhookRepository(client)
            val saved =
                """{"url":"$HOOK","format":"json","status":"active","paused":false,""" +
                    """"createdAt":"2026-12-01T09:00:00Z","secret":"$SECRET"}"""
            transport.enqueueResponse(201, saved)
            transport.enqueueResponse(200, """{"secret":"$SECRET"}""")
            transport.enqueueResponse(400, """{"error":"webhook_url_invalid","message":"$HOOK"}""")

            repository.save(HOOK, WebhookFormat.JSON)
            repository.rotateSecret()
            assertFailsWith<DomainError.WebhookUrlInvalid> { repository.save(HOOK, WebhookFormat.JSON) }

            assertTrue("← PUT /v1/me/webhook 201" in lines)
            assertFalse(lines.any { SECRET in it || HOOK in it || "private-path" in it })
            assertEquals(emptyList(), lines.filter { "{" in it })
        }
}
