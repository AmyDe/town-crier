package uk.towncrierapp.data.api

import kotlinx.serialization.json.Json
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import uk.towncrierapp.domain.auth.DomainError

/** The error for a failed response, from its status and, where the body carries one, its `error` code. */
internal fun apiError(
    status: Int,
    body: String,
): DomainError {
    val fields = jsonObjectOrNull(body)
    val coded =
        when (status) {
            400 -> {
                badRequest(fields.string("error"))
            }

            403 -> {
                forbidden(fields)
            }

            404 -> {
                if (fields.string("error") ==
                    "webhook_not_found"
                ) {
                    DomainError.WebhookNotFound
                } else {
                    DomainError.NotFound
                }
            }

            409 -> {
                conflict(fields.string("error"))
            }

            429 -> {
                DomainError.WebhookTestCooldown.takeIf { fields.string("error") == "webhook_test_cooldown" }
            }

            503 -> {
                DomainError.BillingUnavailable.takeIf { fields.string("error") == "billing_unavailable" }
            }

            else -> {
                null
            }
        }
    return coded ?: DomainError.ServerError(status, body.ifBlank { null })
}

private fun badRequest(code: String?): DomainError? =
    when (code) {
        "boundary_too_large" -> DomainError.BoundaryTooLarge
        "work_tag_invalid", "work_tag_group_invalid" -> DomainError.WorkTagsOutOfDate
        "webhook_url_invalid" -> DomainError.WebhookUrlInvalid
        "webhook_format_invalid" -> DomainError.WebhookFormatInvalid
        else -> null
    }

private fun forbidden(fields: JsonObject?): DomainError? =
    when (fields.string("error")) {
        "insufficient_entitlement" -> fields.string("required")?.let { DomainError.InsufficientEntitlement(it) }
        "webhook_requires_pro" -> DomainError.WebhookRequiresPro
        "work_tags_require_pro" -> DomainError.InsufficientEntitlement("pro")
        "boundary_requires_paid_tier" -> DomainError.CustomShapeRequiresPaidPlan
        else -> null
    }

private fun conflict(code: String?): DomainError? =
    when (code) {
        "zone_name_taken" -> DomainError.WatchZoneNameTaken
        "transaction_already_claimed" -> DomainError.TransactionAlreadyClaimed
        else -> null
    }

private fun jsonObjectOrNull(body: String): JsonObject? =
    try {
        Json.parseToJsonElement(body) as? JsonObject
    } catch (
        @Suppress("SwallowedException") e: IllegalArgumentException,
    ) {
        // A proxy's HTML page is a routine error body; the status alone then decides.
        null
    }

private fun JsonObject?.string(name: String): String? =
    (this?.get(name) as? JsonPrimitive)
        ?.takeIf {
            it.isString
        }?.content
