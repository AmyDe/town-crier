package uk.towncrierapp.domain.webhooks

import java.time.Instant

/** The user's outbound webhook for alerts. */
public data class Webhook(
    public val url: String,
    /** `null` means a format this build does not know. */
    public val format: WebhookFormat?,
    public val status: WebhookStatus,
    /** Why the server switched the webhook off. `null` when unknown or not switched off. */
    public val disabledReason: WebhookDisabledReason?,
    /** `true` when the account is not on Pro, so the server sends no alerts. */
    public val isPaused: Boolean,
    public val createdAt: Instant,
    public val lastSuccessAt: Instant?,
    public val lastFailureAt: Instant?,
    /** `null` when there is no failure, or the reason is not one this build knows. */
    public val lastFailureReason: WebhookFailureReason?,
    public val lastFailureStatus: Int?,
) {
    /** What the server does with alerts now. A pause wins over a switch-off. */
    public val delivery: WebhookDelivery
        get() =
            when {
                isPaused -> WebhookDelivery.PAUSED
                status == WebhookStatus.ACTIVE -> WebhookDelivery.ACTIVE
                else -> WebhookDelivery.SWITCHED_OFF
            }
}

public enum class WebhookDelivery { ACTIVE, SWITCHED_OFF, PAUSED }

/** The body a webhook receives. */
public enum class WebhookFormat(
    public val wireValue: String,
) {
    JSON("json"),
    SLACK("slack"),
    DISCORD("discord"),
    ;

    public companion object {
        public fun fromWireValue(value: String): WebhookFormat? = entries.firstOrNull { it.wireValue == value }
    }
}

public enum class WebhookStatus(
    public val wireValue: String,
) {
    ACTIVE("active"),
    DISABLED("disabled"),
    ;

    public companion object {
        public fun fromWireValue(value: String): WebhookStatus? = entries.firstOrNull { it.wireValue == value }
    }
}

public enum class WebhookDisabledReason(
    public val wireValue: String,
) {
    FAILURES("failures"),
    GONE("gone"),
    ;

    public companion object {
        public fun fromWireValue(value: String): WebhookDisabledReason? = entries.firstOrNull { it.wireValue == value }
    }
}

public enum class WebhookFailureReason(
    public val wireValue: String,
) {
    GONE("gone"),
    HTTP_STATUS("http_status"),
    BLOCKED_ADDRESS("blocked_address"),
    TIMEOUT("timeout"),
    TLS("tls"),
    CONNECTION("connection"),
    ;

    public companion object {
        public fun fromWireValue(value: String): WebhookFailureReason? = entries.firstOrNull { it.wireValue == value }
    }
}

/**
 * The key that signs deliveries. The server returns it only once. Keep it in memory only; [toString] never
 * holds the value, so it cannot reach a log or a crash report.
 */
public class SigningSecret(
    public val value: String,
) {
    override fun equals(other: Any?): Boolean = other is SigningSecret && other.value == value

    override fun hashCode(): Int = value.hashCode()

    override fun toString(): String = "SigningSecret(redacted)"
}

public data class WebhookSaveResult(
    public val webhook: Webhook,
    /** Present only when the save created the webhook. */
    public val secret: SigningSecret?,
)

public data class WebhookTestResult(
    public val delivered: Boolean,
    public val status: Int?,
    public val failureReason: WebhookFailureReason?,
)
