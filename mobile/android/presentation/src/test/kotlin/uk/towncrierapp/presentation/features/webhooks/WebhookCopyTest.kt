package uk.towncrierapp.presentation.features.webhooks

import org.junit.jupiter.api.Test
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.webhooks.WebhookDisabledReason
import uk.towncrierapp.domain.webhooks.WebhookFailureReason
import uk.towncrierapp.domain.webhooks.WebhookFormat
import uk.towncrierapp.domain.webhooks.WebhookTestResult
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.errors.StringResources
import java.io.File
import java.time.Instant
import java.time.ZoneId
import kotlin.test.assertEquals
import kotlin.test.assertFalse

class WebhookCopyTest {
    private val strings = StringResources("strings_webhooks.xml")
    private val shared = StringResources()

    @Test
    fun `a format this build does not know is shown as Other`() {
        assertEquals(
            listOf("JSON", "Slack", "Discord", "Other"),
            (WebhookFormat.entries + null).map { strings.text(formatNameRes(it)) },
        )
    }

    @Test
    fun `each failure reason has its own sentence`() {
        assertEquals(
            listOf(
                "It answered 410, which means the address no longer exists.",
                "It answered with status 503.",
                "That address points somewhere we're not allowed to send to.",
                "It took too long to answer.",
                "We couldn't make a secure connection. Check its certificate.",
                "We couldn't connect to it.",
            ),
            WebhookFailureReason.entries.map { rendered(failureReasonLine(it, 503)) },
        )
        assertEquals(
            "It answered with an error status.",
            rendered(failureReasonLine(WebhookFailureReason.HTTP_STATUS, null)),
        )
    }

    @Test
    fun `a test result says whether it was delivered and why not`() {
        fun text(result: WebhookTestResult) = testResultLines(result).joinToString(" ", transform = ::rendered)

        assertEquals("Test event delivered (status 200).", text(WebhookTestResult(true, 200, null)))
        assertEquals("Test event delivered.", text(WebhookTestResult(true, null, null)))
        assertEquals(
            "Test event not delivered. It took too long to answer.",
            text(WebhookTestResult(false, null, WebhookFailureReason.TIMEOUT)),
        )
        assertEquals("Test event not delivered.", text(WebhookTestResult(false, 500, null)))
    }

    @Test
    fun `a switched-off webhook explains why`() {
        assertEquals(
            R.string.webhooks_switched_off_gone,
            switchedOffReasonRes(WebhookDisabledReason.GONE),
        )
        listOf(WebhookDisabledReason.FAILURES, null).forEach {
            assertEquals(R.string.webhooks_switched_off_failures, switchedOffReasonRes(it))
        }
    }

    @Test
    fun `webhook errors use their agreed sentences`() {
        val expected =
            mapOf(
                DomainError.WebhookUrlInvalid to "Enter a public https address. Only port 443 works.",
                DomainError.WebhookFormatInvalid to "Choose JSON, Slack or Discord.",
                DomainError.WebhookRequiresPro to "Webhooks need a Pro subscription.",
                DomainError.WebhookTestCooldown to "Wait 10 seconds before you send another test.",
                DomainError.WebhookNotFound to "That webhook no longer exists.",
            )

        expected.forEach { (error, text) ->
            assertEquals(text, shared.text(problemMessageRes(WebhookProblem(error, WebhookOperation.SAVE))))
        }
    }

    @Test
    fun `session and network failures use the app-wide sentences`() {
        assertEquals(
            R.string.error_message_session_expired,
            problemMessageRes(WebhookProblem(DomainError.SessionExpired, WebhookOperation.TEST)),
        )
        assertEquals(
            R.string.error_message_network,
            problemMessageRes(WebhookProblem(DomainError.NetworkUnavailable, WebhookOperation.TEST)),
        )
    }

    @Test
    fun `any other failure names the action that failed`() {
        val error = DomainError.ServerError(500, null)
        val expected =
            mapOf(
                WebhookOperation.SAVE to "We couldn't save your webhook. Try again in a moment.",
                WebhookOperation.REMOVE to "We couldn't remove your webhook. Try again in a moment.",
                WebhookOperation.TEST to "We couldn't send the test event. Try again in a moment.",
                WebhookOperation.ROTATE to "We couldn't rotate the secret. Try again in a moment.",
                WebhookOperation.LOAD to "We couldn't load your webhook. Try again in a moment.",
            )

        expected.forEach { (operation, text) ->
            assertEquals(text, strings.text(problemMessageRes(WebhookProblem(error, operation))))
        }
    }

    @Test
    fun `delivery times read as a local date and time`() {
        val instant = Instant.parse("2026-06-14T21:13:00Z")

        assertEquals("14 Jun 2026, 22:13", formatDeliveryTime(instant, ZoneId.of("Europe/London")))
    }

    @Test
    fun `no webhook string has an em dash or says how often alerts are checked`() {
        val source = File("src/main/res/values/strings_webhooks.xml").readText()

        assertFalse("—" in source)
        listOf("hourly", "every 15", "real time", "instantly").forEach {
            assertFalse(it in source.lowercase(), it)
        }
    }

    private fun rendered(line: CopyLine): String {
        val source = strings.text(line.res)
        return line.argument?.let { source.format(it) } ?: source
    }
}
