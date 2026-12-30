package uk.towncrierapp.presentation.errors

import androidx.annotation.StringRes
import androidx.compose.runtime.Composable
import androidx.compose.ui.res.stringResource
import uk.towncrierapp.domain.auth.DomainError
import uk.towncrierapp.presentation.R

/** What the user is told about a [DomainError]. Never carries server or exception text. */
internal data class ErrorCopy(
    @StringRes val titleRes: Int,
    @StringRes val messageRes: Int,
    val messageArg: String? = null,
)

@Suppress("CyclomaticComplexMethod", "LongMethod") // one branch per error, so the compiler checks none is missed
internal fun DomainError.userCopy(): ErrorCopy =
    when (this) {
        DomainError.NetworkUnavailable -> {
            ErrorCopy(R.string.error_title_no_connection, R.string.error_message_network)
        }

        is DomainError.ServerError -> {
            ErrorCopy(R.string.error_title_server, R.string.error_message_server)
        }

        DomainError.SessionExpired -> {
            ErrorCopy(R.string.error_title_session_expired, R.string.error_message_session_expired)
        }

        DomainError.AuthenticationCancelled,
        is DomainError.AuthenticationFailed,
        -> {
            ErrorCopy(R.string.error_title_sign_in_failed, R.string.error_message_sign_in_failed)
        }

        is DomainError.LogoutFailed -> {
            ErrorCopy(R.string.error_title_sign_out_failed, R.string.error_message_sign_out_failed)
        }

        DomainError.NotFound -> {
            ErrorCopy(R.string.error_title_not_found, R.string.error_message_not_found)
        }

        DomainError.NotificationPermissionDenied -> {
            ErrorCopy(R.string.error_title_generic, R.string.error_message_notification_permission)
        }

        DomainError.PurchasePending -> {
            ErrorCopy(R.string.error_title_purchase_pending, R.string.error_message_purchase_pending)
        }

        DomainError.BillingUnavailable -> {
            ErrorCopy(R.string.error_title_purchase, R.string.error_message_billing_unavailable)
        }

        DomainError.PurchaseFailed,
        DomainError.PurchaseCancelled,
        DomainError.RestoreFailed,
        DomainError.ProductNotFound,
        -> {
            ErrorCopy(R.string.error_title_purchase, R.string.error_message_purchase)
        }

        is DomainError.InsufficientEntitlement -> {
            ErrorCopy(R.string.error_title_upgrade_required, R.string.error_message_upgrade_required)
        }

        DomainError.CustomShapeRequiresPaidPlan -> {
            ErrorCopy(R.string.error_title_upgrade_required, R.string.error_message_custom_shape)
        }

        DomainError.DeviceLocalZoneLimitReached -> {
            ErrorCopy(R.string.error_title_area_limit, R.string.error_message_area_limit)
        }

        is DomainError.InvalidPostcode -> {
            ErrorCopy(R.string.error_title_invalid_postcode, R.string.error_message_invalid_postcode, postcode)
        }

        is DomainError.GeocodingFailed -> {
            ErrorCopy(R.string.error_title_postcode_not_found, R.string.error_message_postcode_not_found)
        }

        DomainError.BoundaryVertexCount -> {
            ErrorCopy(R.string.error_title_invalid_area, R.string.error_message_boundary_vertex_count)
        }

        DomainError.BoundaryDuplicatePoint -> {
            ErrorCopy(R.string.error_title_invalid_area, R.string.error_message_boundary_duplicate_point)
        }

        DomainError.BoundarySelfIntersecting -> {
            ErrorCopy(R.string.error_title_invalid_area, R.string.error_message_boundary_self_intersecting)
        }

        DomainError.BoundaryOutOfBounds -> {
            ErrorCopy(R.string.error_title_invalid_area, R.string.error_message_boundary_out_of_bounds)
        }

        DomainError.BoundaryTooLarge -> {
            ErrorCopy(R.string.error_title_invalid_area, R.string.error_message_boundary_too_large)
        }

        DomainError.WatchZoneNameTaken -> {
            ErrorCopy(R.string.error_title_name_taken, R.string.error_message_zone_name_taken)
        }

        DomainError.TransactionAlreadyClaimed -> {
            ErrorCopy(R.string.error_title_subscription_claimed, R.string.error_message_transaction_claimed)
        }

        DomainError.WebhookUrlInvalid -> {
            ErrorCopy(R.string.error_title_webhook, R.string.error_message_webhook_url_invalid)
        }

        DomainError.WebhookFormatInvalid -> {
            ErrorCopy(R.string.error_title_webhook, R.string.error_message_webhook_format_invalid)
        }

        DomainError.WebhookRequiresPro -> {
            ErrorCopy(R.string.error_title_webhook, R.string.error_message_webhook_requires_pro)
        }

        DomainError.WebhookTestCooldown -> {
            ErrorCopy(R.string.error_title_webhook, R.string.error_message_webhook_test_cooldown)
        }

        DomainError.WebhookNotFound -> {
            ErrorCopy(R.string.error_title_webhook, R.string.error_message_webhook_not_found)
        }

        DomainError.WorkTagsOutOfDate -> {
            ErrorCopy(R.string.error_title_generic, R.string.error_message_work_tags_out_of_date)
        }

        is DomainError.Unexpected -> {
            ErrorCopy(R.string.error_title_generic, R.string.error_message_unexpected)
        }
    }

@Composable
internal fun errorMessageText(error: DomainError): String {
    val copy = error.userCopy()
    val arg = copy.messageArg
    return if (arg == null) stringResource(copy.messageRes) else stringResource(copy.messageRes, arg)
}
