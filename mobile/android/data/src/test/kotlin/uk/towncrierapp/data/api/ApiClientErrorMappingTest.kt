package uk.towncrierapp.data.api

import kotlinx.coroutines.test.runTest
import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.auth.FakeAuthenticationService
import kotlin.test.assertEquals
import kotlin.test.assertFailsWith

/** HTTP status plus the body's `error` code, mapped to [DomainError]. */
class ApiClientErrorMappingTest {
    private suspend fun errorFor(
        status: Int,
        body: String,
    ): DomainError {
        val transport = FakeHttpTransport()
        transport.enqueueResponse(status, body)
        val sut = ApiClient("https://api-dev.towncrierapp.uk", transport, FakeAuthenticationService())
        return assertFailsWith<DomainError> {
            sut.request(ApiEndpoint.post("/v1/things", "{}"), TestResponse.serializer())
        }
    }

    private fun coded(code: String) = """{"error":"$code","message":"Server words."}"""

    @Test
    fun `each error code maps to its own error`() =
        runTest {
            val cases =
                listOf(
                    Triple(400, "boundary_too_large", DomainError.BoundaryTooLarge),
                    Triple(400, "work_tag_invalid", DomainError.WorkTagsOutOfDate),
                    Triple(400, "work_tag_group_invalid", DomainError.WorkTagsOutOfDate),
                    Triple(400, "webhook_url_invalid", DomainError.WebhookUrlInvalid),
                    Triple(400, "webhook_format_invalid", DomainError.WebhookFormatInvalid),
                    Triple(403, "webhook_requires_pro", DomainError.WebhookRequiresPro),
                    Triple(403, "work_tags_require_pro", DomainError.InsufficientEntitlement("pro")),
                    Triple(403, "boundary_requires_paid_tier", DomainError.InsufficientEntitlement("personal")),
                    Triple(404, "webhook_not_found", DomainError.WebhookNotFound),
                    Triple(409, "zone_name_taken", DomainError.WatchZoneNameTaken),
                    Triple(409, "transaction_already_claimed", DomainError.TransactionAlreadyClaimed),
                    Triple(429, "webhook_test_cooldown", DomainError.WebhookTestCooldown),
                )

            cases.forEach { (status, code, expected) ->
                assertEquals(expected, errorFor(status, coded(code)), "$status $code")
            }
        }

    @Test
    fun `an unknown code keeps the status and body`() =
        runTest {
            val body = coded("validation_failed")

            assertEquals(DomainError.ServerError(400, body), errorFor(400, body))
        }

    @Test
    fun `a code under the wrong status is not honoured`() =
        runTest {
            val body = coded("zone_name_taken")

            assertEquals(DomainError.ServerError(500, body), errorFor(500, body))
        }

    @Test
    fun `the middleware envelope falls back to the status`() =
        runTest {
            val body = """{"Status":429,"Title":"Too Many Requests","Detail":"Slow down."}"""

            assertEquals(DomainError.ServerError(429, body), errorFor(429, body))
        }

    @Test
    fun `a body that is not the expected JSON falls back to the status`() =
        runTest {
            listOf("<html>gateway</html>", "", "[1,2]", """{"error":{"nested":true}}""", "null").forEach { body ->
                listOf(400, 403, 409, 429).forEach { status ->
                    assertEquals(
                        DomainError.ServerError(status, body.ifBlank { null }),
                        errorFor(status, body),
                        "$status $body",
                    )
                }
            }
        }
}
