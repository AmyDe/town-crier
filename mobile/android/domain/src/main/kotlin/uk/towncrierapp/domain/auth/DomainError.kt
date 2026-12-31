package uk.towncrierapp.domain.auth

/** The failures `:data` throws and `:presentation` words for the user. */
public sealed class DomainError : Exception() {
    /** No session (or an unrecoverable refresh failure) — the user must sign in again. */
    public object SessionExpired : DomainError()

    /** The transport itself failed (no connectivity, DNS, timeout, ...). */
    public object NetworkUnavailable : DomainError()

    /** The resource genuinely does not exist (HTTP 404). */
    public object NotFound : DomainError()

    /** The action needs the [required] tier. */
    public data class InsufficientEntitlement(
        public val required: String,
    ) : DomainError()

    /** The server refused a custom shape because the account is not on a paid plan. */
    public object CustomShapeRequiresPaidPlan : DomainError()

    /** [postcode] is not a well-formed UK postcode. */
    public data class InvalidPostcode(
        public val postcode: String,
    ) : DomainError()

    /** No location could be found for [postcode]. */
    public data class GeocodingFailed(
        public val postcode: String,
    ) : DomainError()

    public object BoundaryVertexCount : DomainError()

    public object BoundaryDuplicatePoint : DomainError()

    public object BoundarySelfIntersecting : DomainError()

    public object BoundaryOutOfBounds : DomainError()

    public object BoundaryTooLarge : DomainError()

    public object WatchZoneNameTaken : DomainError()

    /** The store subscription is linked to a different account. */
    public object TransactionAlreadyClaimed : DomainError()

    public object WebhookUrlInvalid : DomainError()

    public object WebhookFormatInvalid : DomainError()

    public object WebhookRequiresPro : DomainError()

    public object WebhookTestCooldown : DomainError()

    public object WebhookNotFound : DomainError()

    /** A zone's work filter holds a key the server does not know. */
    public object WorkTagsOutOfDate : DomainError()

    public object NotificationPermissionDenied : DomainError()

    public object PurchasePending : DomainError()

    public object PurchaseFailed : DomainError()

    public object PurchaseCancelled : DomainError()

    public object ProductNotFound : DomainError()

    /** The server cannot record Play purchases now. */
    public object BillingUnavailable : DomainError()

    public object RestoreFailed : DomainError()

    public object DeviceLocalZoneLimitReached : DomainError()

    /** Any other HTTP error (>= 400 and not one of the cases above). [body] is the raw response text. */
    public data class ServerError(
        public val status: Int,
        public val body: String?,
    ) : DomainError()

    /** The user closed the sign-in browser. Nothing went wrong, so nothing is shown. */
    public object AuthenticationCancelled : DomainError()

    /**
     * Sign-in itself failed (provider error, ...). The optional
     * [cause] overload calls [initCause] rather than storing a property, so
     * `cause` stays out of `equals`/`copy` while keeping the original SDK
     * exception in the stack trace.
     */
    public data class AuthenticationFailed(
        public val reason: String,
    ) : DomainError() {
        public constructor(reason: String, cause: Throwable) : this(reason) {
            initCause(cause)
        }
    }

    /** Sign-out failed to fully clear the remote session. See [AuthenticationFailed] on the [cause] overload. */
    public data class LogoutFailed(
        public val reason: String,
    ) : DomainError() {
        public constructor(reason: String, cause: Throwable) : this(reason) {
            initCause(cause)
        }
    }

    /** A failure that doesn't fit the cases above (e.g. a malformed response body). See [AuthenticationFailed] on the [cause] overload. */
    public data class Unexpected(
        public val reason: String,
    ) : DomainError() {
        public constructor(reason: String, cause: Throwable) : this(reason) {
            initCause(cause)
        }
    }
}

/** Whether the same action may succeed if tried again unchanged. */
public val DomainError.isRetryable: Boolean
    get() =
        when (this) {
            DomainError.NetworkUnavailable,
            DomainError.BillingUnavailable,
            DomainError.SessionExpired,
            DomainError.PurchaseFailed,
            DomainError.RestoreFailed,
            DomainError.WebhookTestCooldown,
            is DomainError.ServerError,
            is DomainError.Unexpected,
            is DomainError.LogoutFailed,
            -> true

            DomainError.NotFound,
            DomainError.AuthenticationCancelled,
            // The postcode itself is unknown.
            is DomainError.GeocodingFailed,
            DomainError.BoundaryVertexCount,
            DomainError.BoundaryDuplicatePoint,
            DomainError.BoundarySelfIntersecting,
            DomainError.BoundaryOutOfBounds,
            DomainError.CustomShapeRequiresPaidPlan,
            DomainError.BoundaryTooLarge,
            DomainError.WatchZoneNameTaken,
            DomainError.TransactionAlreadyClaimed,
            DomainError.WebhookUrlInvalid,
            DomainError.WebhookFormatInvalid,
            DomainError.WebhookRequiresPro,
            DomainError.WebhookNotFound,
            DomainError.WorkTagsOutOfDate,
            DomainError.NotificationPermissionDenied,
            DomainError.PurchasePending,
            DomainError.PurchaseCancelled,
            DomainError.ProductNotFound,
            DomainError.DeviceLocalZoneLimitReached,
            is DomainError.InvalidPostcode,
            is DomainError.InsufficientEntitlement,
            is DomainError.AuthenticationFailed,
            -> false
        }
