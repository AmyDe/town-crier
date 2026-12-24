// Named for the screen's words, not for the one class among them.
@file:Suppress("MatchingDeclarationName")

package uk.towncrierapp.presentation.features.webhooks

import androidx.annotation.StringRes
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.domain.webhooks.WebhookDisabledReason
import uk.towncrierapp.domain.webhooks.WebhookFailureReason
import uk.towncrierapp.domain.webhooks.WebhookFormat
import uk.towncrierapp.domain.webhooks.WebhookTestResult
import uk.towncrierapp.presentation.R
import uk.towncrierapp.presentation.errors.userCopy
import java.time.Instant
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.util.Locale

internal data class CopyLine(
    @StringRes val res: Int,
    val argument: Int? = null,
)

@StringRes
internal fun formatNameRes(format: WebhookFormat?): Int =
    when (format) {
        WebhookFormat.JSON -> R.string.webhooks_format_json
        WebhookFormat.SLACK -> R.string.webhooks_format_slack
        WebhookFormat.DISCORD -> R.string.webhooks_format_discord
        null -> R.string.webhooks_format_other
    }

internal fun failureReasonLine(
    reason: WebhookFailureReason,
    status: Int?,
): CopyLine =
    when (reason) {
        WebhookFailureReason.GONE -> {
            CopyLine(R.string.webhooks_failure_gone)
        }

        WebhookFailureReason.HTTP_STATUS -> {
            status?.let { CopyLine(R.string.webhooks_failure_status, it) }
                ?: CopyLine(R.string.webhooks_failure_status_unknown)
        }

        WebhookFailureReason.BLOCKED_ADDRESS -> {
            CopyLine(R.string.webhooks_failure_blocked)
        }

        WebhookFailureReason.TIMEOUT -> {
            CopyLine(R.string.webhooks_failure_timeout)
        }

        WebhookFailureReason.TLS -> {
            CopyLine(R.string.webhooks_failure_tls)
        }

        WebhookFailureReason.CONNECTION -> {
            CopyLine(R.string.webhooks_failure_connection)
        }
    }

/** The sentences for a test event, to be read one after the other. */
internal fun testResultLines(result: WebhookTestResult): List<CopyLine> =
    if (result.delivered) {
        listOf(
            result.status?.let { CopyLine(R.string.webhooks_test_delivered_status, it) }
                ?: CopyLine(R.string.webhooks_test_delivered),
        )
    } else {
        listOfNotNull(
            CopyLine(R.string.webhooks_test_not_delivered),
            result.failureReason?.let { failureReasonLine(it, result.status) },
        )
    }

@StringRes
internal fun switchedOffReasonRes(reason: WebhookDisabledReason?): Int =
    if (reason == WebhookDisabledReason.GONE) {
        R.string.webhooks_switched_off_gone
    } else {
        R.string.webhooks_switched_off_failures
    }

@StringRes
internal fun problemMessageRes(problem: WebhookProblem): Int =
    when (problem.error) {
        DomainError.SessionExpired,
        DomainError.NetworkUnavailable,
        DomainError.WebhookUrlInvalid,
        DomainError.WebhookFormatInvalid,
        DomainError.WebhookRequiresPro,
        DomainError.WebhookTestCooldown,
        DomainError.WebhookNotFound,
        -> problem.error.userCopy().messageRes

        else -> operationFailureRes(problem.operation)
    }

@StringRes
private fun operationFailureRes(operation: WebhookOperation): Int =
    when (operation) {
        WebhookOperation.LOAD -> R.string.webhooks_error_load
        WebhookOperation.SAVE -> R.string.webhooks_error_save
        WebhookOperation.TEST -> R.string.webhooks_error_test
        WebhookOperation.ROTATE -> R.string.webhooks_error_rotate
        WebhookOperation.REMOVE -> R.string.webhooks_error_remove
    }

private val deliveryTimeFormatter = DateTimeFormatter.ofPattern("d MMM yyyy, HH:mm", Locale.UK)

internal fun formatDeliveryTime(
    instant: Instant,
    zone: ZoneId,
): String = deliveryTimeFormatter.format(instant.atZone(zone))
